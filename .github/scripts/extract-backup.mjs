import {
    createCipheriv,
    createHash,
    createHmac,
    pbkdf2Sync,
    timingSafeEqual,
} from 'node:crypto';
import { lstat, mkdir, open, readdir, rm, stat } from 'node:fs/promises';
import { dirname, join, relative, sep } from 'node:path';
import { pathToFileURL } from 'node:url';
import { inflateRawSync } from 'node:zlib';

const EOCD_SIG = 0x06054b50;
const ZIP64_LOCATOR_SIG = 0x07064b50;
const ZIP64_EOCD_SIG = 0x06064b50;
const CD_SIG = 0x02014b50;
const LFH_SIG = 0x04034b50;
const AES_EXTRA_ID = 0x9901;
const ZIP64_EXTRA_ID = 0x0001;
const AES_256_STRENGTH = 0x03;

async function readExact(fh, position, length) {
    const buffer = Buffer.alloc(length);
    let offset = 0;

    while (offset < length) {
        const { bytesRead } = await fh.read(
            buffer,
            offset,
            length - offset,
            position + offset,
        );

        if (bytesRead === 0) {
            throw new Error('Unexpected end of backup archive.');
        }

        offset += bytesRead;
    }

    return buffer;
}

function parseExtraFields(extra) {
    const fields = new Map();
    let offset = 0;

    while (offset + 4 <= extra.length) {
        const id = extra.readUInt16LE(offset);
        const size = extra.readUInt16LE(offset + 2);
        const start = offset + 4;
        const end = start + size;

        if (end > extra.length) {
            throw new Error('Malformed extra field in backup archive.');
        }

        fields.set(id, extra.subarray(start, end));
        offset = end;
    }

    return fields;
}

function incrementLittleEndianCounter(counter) {
    for (let i = 0; i < counter.length; i++) {
        counter[i] = (counter[i] + 1) & 0xff;

        if (counter[i] !== 0) {
            break;
        }
    }
}

function decryptWinZipAes256(ciphertext, encKey) {
    const cipher = createCipheriv('aes-256-ecb', encKey, null);
    cipher.setAutoPadding(false);
    const counter = Buffer.alloc(16);
    counter[0] = 1;
    const output = Buffer.allocUnsafe(ciphertext.length);

    for (let offset = 0; offset < ciphertext.length; offset += 16) {
        const keystream = cipher.update(counter);
        incrementLittleEndianCounter(counter);
        const blockLen = Math.min(16, ciphertext.length - offset);

        for (let i = 0; i < blockLen; i++) {
            output[offset + i] = ciphertext[offset + i] ^ keystream[i];
        }
    }

    return output;
}

async function locateCentralDirectory(fh, fileSize) {
    const tailLen = Math.min(fileSize, 65557);
    const tailStart = fileSize - tailLen;
    const tail = await readExact(fh, tailStart, tailLen);
    let eocdIndex = -1;

    for (let i = tail.length - 22; i >= 0; i--) {
        if (tail.readUInt32LE(i) === EOCD_SIG) {
            const commentLen = tail.readUInt16LE(i + 20);

            if (i + 22 + commentLen === tail.length) {
                eocdIndex = i;
                break;
            }
        }
    }

    if (eocdIndex === -1) {
        throw new Error('Cannot open the downloaded backup archive.');
    }

    let entryCount = tail.readUInt16LE(eocdIndex + 10);
    let cdSize = tail.readUInt32LE(eocdIndex + 12);
    let cdOffset = tail.readUInt32LE(eocdIndex + 16);

    if (
        entryCount === 0xffff ||
        cdSize === 0xffffffff ||
        cdOffset === 0xffffffff
    ) {
        const locatorOffset = tailStart + eocdIndex - 20;

        if (locatorOffset < 0) {
            throw new Error('Malformed ZIP64 locator in backup archive.');
        }

        const locator = await readExact(fh, locatorOffset, 20);

        if (locator.readUInt32LE(0) !== ZIP64_LOCATOR_SIG) {
            throw new Error('Missing ZIP64 locator in backup archive.');
        }

        const zip64Offset = Number(locator.readBigUInt64LE(8));
        const zip64 = await readExact(fh, zip64Offset, 56);

        if (zip64.readUInt32LE(0) !== ZIP64_EOCD_SIG) {
            throw new Error('Missing ZIP64 central directory record.');
        }

        entryCount = Number(zip64.readBigUInt64LE(32));
        cdSize = Number(zip64.readBigUInt64LE(40));
        cdOffset = Number(zip64.readBigUInt64LE(48));
    }

    return { entryCount, cdSize, cdOffset };
}

async function sha256File(filePath) {
    const fh = await open(filePath, 'r');

    try {
        const hash = createHash('sha256');
        const chunk = Buffer.allocUnsafe(64 * 1024);
        let position = 0;

        while (true) {
            const { bytesRead } = await fh.read(
                chunk,
                0,
                chunk.length,
                position,
            );

            if (bytesRead === 0) {
                break;
            }

            hash.update(chunk.subarray(0, bytesRead));
            position += bytesRead;
        }

        return hash.digest();
    } finally {
        await fh.close();
    }
}

async function listSourceFiles(dir, base = dir) {
    const result = [];
    const entries = await readdir(dir);

    for (const entry of entries) {
        const fullPath = join(dir, entry);
        const info = await lstat(fullPath);

        if (info.isDirectory()) {
            result.push(...(await listSourceFiles(fullPath, base)));
        } else if (info.isFile()) {
            result.push(relative(base, fullPath).split(sep).join('/'));
        }
    }

    return result;
}

export async function extractBackup({
    archivePath,
    destination,
    source = null,
    password = '',
}) {
    let fh;

    try {
        fh = await open(archivePath, 'r');
    } catch {
        throw new Error('Cannot open the downloaded backup archive.');
    }

    let verifiedFiles = 0;

    try {
        const archiveStats = await fh.stat();
        const { entryCount, cdSize, cdOffset } = await locateCentralDirectory(
            fh,
            archiveStats.size,
        );
        const cd = await readExact(fh, cdOffset, cdSize);
        let offset = 0;

        for (let index = 0; index < entryCount; index++) {
            if (offset + 46 > cd.length || cd.readUInt32LE(offset) !== CD_SIG) {
                throw new Error('Malformed central directory entry.');
            }

            const flags = cd.readUInt16LE(offset + 8);
            const method = cd.readUInt16LE(offset + 10);
            let compressedSize = cd.readUInt32LE(offset + 20);
            let uncompressedSize = cd.readUInt32LE(offset + 24);
            const nameLen = cd.readUInt16LE(offset + 28);
            const extraLen = cd.readUInt16LE(offset + 30);
            const commentLen = cd.readUInt16LE(offset + 32);
            let localHeaderOffset = cd.readUInt32LE(offset + 42);
            const nameStart = offset + 46;
            const extraStart = nameStart + nameLen;
            const extraEnd = extraStart + extraLen;
            const name = cd.subarray(nameStart, extraStart).toString('utf8');
            const extra = parseExtraFields(cd.subarray(extraStart, extraEnd));
            offset = extraEnd + commentLen;

            if (name.endsWith('/')) {
                continue;
            }

            if (
                compressedSize === 0xffffffff ||
                uncompressedSize === 0xffffffff ||
                localHeaderOffset === 0xffffffff
            ) {
                const zip64Extra = extra.get(ZIP64_EXTRA_ID);

                if (!zip64Extra) {
                    throw new Error('Missing ZIP64 extra field.');
                }

                let zOffset = 0;

                if (uncompressedSize === 0xffffffff) {
                    uncompressedSize = Number(
                        zip64Extra.readBigUInt64LE(zOffset),
                    );
                    zOffset += 8;
                }

                if (compressedSize === 0xffffffff) {
                    compressedSize = Number(
                        zip64Extra.readBigUInt64LE(zOffset),
                    );
                    zOffset += 8;
                }

                if (localHeaderOffset === 0xffffffff) {
                    localHeaderOffset = Number(
                        zip64Extra.readBigUInt64LE(zOffset),
                    );
                }
            }

            const aesExtra = extra.get(AES_EXTRA_ID);

            if (
                name === '' ||
                name.startsWith('/') ||
                name.includes('\\') ||
                name.includes('\0') ||
                name.split('/').includes('..') ||
                (flags & 1) === 0 ||
                method !== 99 ||
                !aesExtra ||
                aesExtra.length !== 7 ||
                aesExtra.subarray(2, 4).toString('ascii') !== 'AE' ||
                aesExtra[4] !== AES_256_STRENGTH
            ) {
                throw new Error('Unexpected or unencrypted backup entry.');
            }

            let sourcePath = null;

            if (source !== null) {
                sourcePath = join(source, name);
                let sourceInfo;

                try {
                    sourceInfo = await lstat(sourcePath);
                } catch {
                    throw new Error('Unexpected or unencrypted backup entry.');
                }

                if (!sourceInfo.isFile() || sourceInfo.isSymbolicLink()) {
                    throw new Error('Unexpected or unencrypted backup entry.');
                }
            }

            const actualMethod = aesExtra.readUInt16LE(5);

            if (actualMethod !== 0 && actualMethod !== 8) {
                throw new Error(
                    'Unsupported compression method in backup entry.',
                );
            }

            const lfh = await readExact(fh, localHeaderOffset, 30);

            if (lfh.readUInt32LE(0) !== LFH_SIG) {
                throw new Error(
                    'Malformed local file header in backup archive.',
                );
            }

            const lfhNameLen = lfh.readUInt16LE(26);
            const lfhExtraLen = lfh.readUInt16LE(28);
            const dataOffset = localHeaderOffset + 30 + lfhNameLen + lfhExtraLen;

            if (compressedSize < 28) {
                throw new Error('Malformed encrypted backup entry.');
            }

            const encryptedData = await readExact(
                fh,
                dataOffset,
                compressedSize,
            );
            const salt = encryptedData.subarray(0, 16);
            const storedPvv = encryptedData.subarray(16, 18);
            const ciphertext = encryptedData.subarray(18, compressedSize - 10);
            const storedAuth = encryptedData.subarray(compressedSize - 10);
            const derived = pbkdf2Sync(password, salt, 1000, 66, 'sha1');
            const encKey = derived.subarray(0, 32);
            const macKey = derived.subarray(32, 64);
            const derivedPvv = derived.subarray(64, 66);

            if (!timingSafeEqual(storedPvv, derivedPvv)) {
                throw new Error(
                    'Recovered bytes differ from the backup source.',
                );
            }

            const auth = createHmac('sha1', macKey)
                .update(ciphertext)
                .digest()
                .subarray(0, 10);

            if (!timingSafeEqual(storedAuth, auth)) {
                throw new Error(
                    'Recovered bytes differ from the backup source.',
                );
            }

            const decrypted = decryptWinZipAes256(ciphertext, encKey);
            const plaintext =
                actualMethod === 8 ? inflateRawSync(decrypted) : decrypted;
            const targetPath = join(destination, name);
            await mkdir(dirname(targetPath), { recursive: true });
            const out = await open(targetPath, 'w', 0o600);

            try {
                await out.writeFile(plaintext);
            } finally {
                await out.close();
            }

            if (sourcePath !== null) {
                const [sourceHash, recoveredHash] = await Promise.all([
                    sha256File(sourcePath),
                    sha256File(targetPath),
                ]);

                if (!timingSafeEqual(sourceHash, recoveredHash)) {
                    await rm(targetPath, { force: true });

                    throw new Error(
                        'Recovered bytes differ from the backup source.',
                    );
                }
            }

            verifiedFiles++;
        }
    } finally {
        await fh.close();
    }

    let dbDumpOk;

    try {
        dbDumpOk = (await stat(join(destination, 'database.dump'))).isFile();
    } catch {
        dbDumpOk = false;
    }

    if (source !== null) {
        const sourceFiles = await listSourceFiles(source);

        for (const rel of sourceFiles) {
            try {
                const info = await stat(join(destination, rel));

                if (!info.isFile()) {
                    throw new Error('missing');
                }
            } catch {
                throw new Error(
                    'A source file is absent from the downloaded archive.',
                );
            }
        }

        if (sourceFiles.length !== verifiedFiles) {
            throw new Error('The downloaded archive is incomplete.');
        }
    }

    if (!dbDumpOk) {
        throw new Error('The downloaded archive is incomplete.');
    }

    return verifiedFiles;
}

if (
    process.argv[1] &&
    import.meta.url === pathToFileURL(process.argv[1]).href
) {
    const [, , archivePath, destination, source] = process.argv;

    if (!archivePath || !destination || !source) {
        throw new Error(
            'Usage: extract-backup.mjs <archive.zip> <destination-dir> <source-dir>',
        );
    }

    const verifiedFiles = await extractBackup({
        archivePath,
        destination,
        source,
        password: process.env.BACKUP_ARCHIVE_PASSWORD ?? '',
    });
    console.log(`Verified SHA-256 for ${verifiedFiles} restored files.`);
}
