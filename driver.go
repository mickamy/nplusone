package nplusone

import (
	"context"
	"database/sql/driver"
)

// WrapDriver wraps a base driver.Driver and returns a new driver that creates
// instrumented connections. Register it under a new name via sql.Register.
//
// Example:
//
//	sql.Register("mysql+nplusone", nplusone.WrapDriver(&mysql.MySQLDriver{}, cfg))
func WrapDriver(base driver.Driver, cfg Config) driver.Driver {
	cfg.applyDefaults()
	return &drv{base: base, cfg: cfg}
}

// WrapConnector wraps a driver.Connector and returns a new connector that
// creates instrumented connections. Useful with sql.OpenDB.
func WrapConnector(base driver.Connector, cfg Config) driver.Connector {
	cfg.applyDefaults()
	return &connector{base: base, cfg: cfg}
}

// drv implements driver.Driver and DriverContext when the underlying driver
// supports it.
type drv struct {
	base driver.Driver
	cfg  Config
}

// Open satisfies driver.Driver. It opens a physical connection using the base
// driver and returns an instrumented conn.
func (d *drv) Open(name string) (driver.Conn, error) {
	c, err := d.base.Open(name)
	if err != nil {
		return nil, err
	}
	return newConn(c, d.cfg), nil
}

// OpenConnector defers to the base driver when it implements DriverContext.
// Otherwise, this wrapper does not provide a legacy fallback.
func (d *drv) OpenConnector(name string) (driver.Connector, error) {
	if dc, ok := d.base.(driver.DriverContext); ok {
		c, err := dc.OpenConnector(name)
		if err != nil {
			return nil, err
		}
		return WrapConnector(c, d.cfg), nil
	}
	// Not supported: base driver must implement DriverContext.
	return nil, driver.ErrSkip
}

// connector implements driver.Connector and yields instrumented conns.
type connector struct {
	base driver.Connector
	cfg  Config
}

func (c *connector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.base.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return newConn(conn, c.cfg), nil
}

func (c *connector) Driver() driver.Driver { return &drv{base: c.base.Driver(), cfg: c.cfg} }
