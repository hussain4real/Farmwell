import { lstat, readdir, readFile, stat } from 'node:fs/promises';
import { basename, join } from 'node:path';

const [, , root, inventory] = process.argv;

if (!root || !inventory) {
    throw new Error('Usage: verify-backup-source.mjs <media-root> <inventory>');
}

async function validateTree(dir) {
    const entries = await readdir(dir);

    for (const entry of entries) {
        const fullPath = join(dir, entry);
        const info = await lstat(fullPath);

        if (info.isSymbolicLink()) {
            throw new Error('A private media path cannot be archived safely.');
        }

        if (info.isDirectory()) {
            await validateTree(fullPath);
            continue;
        }

        if (
            !info.isFile() ||
            /[\r\n]/.test(fullPath) ||
            fullPath.trimEnd() !== fullPath
        ) {
            throw new Error('A private media path cannot be archived safely.');
        }
    }
}

await validateTree(root);

const prefix = (process.env.MEDIA_PREFIX ?? '').replace(/^\/+|\/+$/g, '');
const lines = (await readFile(inventory, 'utf8')).split(/\r?\n/);

for (const row of lines) {
    if (row.trim() === '') {
        continue;
    }

    const [id, name, size] = JSON.parse(row);

    if (
        typeof name !== 'string' ||
        basename(name) !== name ||
        name === '' ||
        name === '.' ||
        name === '..'
    ) {
        throw new Error(`Invalid filename on media record ${id}.`);
    }

    const filePath = prefix
        ? join(root, prefix, String(id), name)
        : join(root, String(id), name);
    let info;

    try {
        info = await stat(filePath);
    } catch {
        throw new Error(`Missing or incomplete file for media record ${id}.`);
    }

    if (!info.isFile() || info.size !== Number(size)) {
        throw new Error(`Missing or incomplete file for media record ${id}.`);
    }
}
