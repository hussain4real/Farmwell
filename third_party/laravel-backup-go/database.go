package backup

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	dbdumper "github.com/spatie/db-dumper-go"
	"go.laravel.com/config"
	"go.laravel.com/date"
)

type FilenameBase string

const (
	DatabaseFilename   FilenameBase = "database"
	ConnectionFilename FilenameBase = "connection"
)

// DumpConfig customizes each fresh dumper after Laravel's final connection
// settings are applied. ResolveDatabase can replace the entire adapter.
type DumpConfig struct {
	Configure       func(connection string, dumper *dbdumper.Dumper) error
	FilenameBase    FilenameBase
	TimestampLayout string
	Extension       string
	Compressor      dbdumper.Compressor
}

func (c DumpConfig) resolve(ctx context.Context, name string) (Database, error) {
	app := config.From(ctx)
	connection, exists := app.Database.Connections[name]
	if !exists && name == "default" {
		connection = app.Database.Connection
		exists = app.Database.Default == ""
		if !exists {
			connection, exists = app.Database.Connections[app.Database.Default]
		}
	}
	if !exists {
		return Database{}, fmt.Errorf("%w: unknown database connection %q", ErrInvalidConfig, name)
	}
	raw := connection.URL
	if len(connection.ReadHosts) > 0 && strings.Contains(connection.ReadHosts[0], "://") {
		raw = connection.ReadHosts[0]
	} else if len(connection.ReadHosts) == 0 && connection.WriteURL != "" {
		raw = connection.WriteURL
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Database{}, fmt.Errorf("%w: invalid database URL for %q", ErrInvalidConfig, name)
	}
	var driver dbdumper.Database
	switch strings.ToLower(u.Scheme) {
	case "mysql":
		driver = dbdumper.MySQL
	case "mariadb":
		driver = dbdumper.MariaDB
	case "postgres", "postgresql", "pgsql":
		driver = dbdumper.PostgreSQL
	case "sqlite", "sqlite3":
		driver = dbdumper.SQLite
	case "mongodb":
		driver = dbdumper.MongoDB
	default:
		return Database{}, fmt.Errorf("%w: unsupported database driver for %q", ErrInvalidConfig, name)
	}
	if len(connection.ReadHosts) > 0 && !strings.Contains(connection.ReadHosts[0], "://") {
		host := connection.ReadHosts[0]
		if u.Host == "" || host == "" {
			return Database{}, fmt.Errorf("%w: read replica needs a server URL", ErrInvalidConfig)
		}
		if (&url.URL{Host: host}).Port() == "" && u.Port() != "" {
			host = net.JoinHostPort(strings.Trim(host, "[]"), u.Port())
		}
		u.Host = host
		raw = u.String()
	}
	dumper := dbdumper.New(driver)
	if err := dumper.SetDatabaseURL(raw); err != nil {
		return Database{}, fmt.Errorf("database connection %q: %w", name, err)
	}
	dumper.Socket = u.Query().Get("unix_socket")
	dumper.DefaultCharacterSet = u.Query().Get("charset")
	dumper.Compressor = c.Compressor
	if c.Configure != nil {
		if err := c.Configure(name, dumper); err != nil {
			return Database{}, err
		}
	}
	if dumper.Database == dbdumper.SQLite {
		if strings.Contains(dumper.DBName, ":memory:") || u.Query().Get("mode") == "memory" {
			return Database{}, fmt.Errorf("%w: SQLite backup requires a file-backed database", ErrInvalidConfig)
		}
		dumper.DBName = absolute(app.App.BasePath, dumper.DBName)
	}
	base := dumper.DBName
	switch c.FilenameBase {
	case "", DatabaseFilename:
		if dumper.Database == dbdumper.SQLite {
			base = name + "-database"
		}
	case ConnectionFilename:
		base = name
	default:
		return Database{}, fmt.Errorf("%w: unknown dump filename base", ErrInvalidConfig)
	}
	if c.TimestampLayout != "" {
		base += "-" + date.Now(ctx).Format(c.TimestampLayout)
	}
	extension := c.Extension
	if extension == "" {
		extension = "sql"
		if dumper.Database == dbdumper.MongoDB {
			extension = "archive"
		}
	}
	filename := string(dumper.Database) + "-" + base + "." + extension
	if dumper.Compressor != nil {
		filename += "." + dumper.Compressor.Extension()
	}
	return Database{Connection: name, Filename: filename, Dump: dumper.DumpToFile}, nil
}
