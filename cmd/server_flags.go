package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/0xHackerSpace/gh-openapi/internal/spec"
	"github.com/spf13/pflag"
)

// serverFlags são --server-var e --server-item (SPEC-011), iguais em
// api add, call e nos comandos gerados.
type serverFlags struct {
	fs   *pflag.FlagSet
	vars *[]string
	item *string
}

func addServerFlags(fs *pflag.FlagSet) serverFlags {
	return serverFlags{
		fs:   fs,
		vars: fs.StringArray("server-var", nil, "set a variable of the spec servers as name=value (repeatable)"),
		// Texto, para o erro não repetir o argumento (SPEC-011-09).
		item: fs.String("server-item", "", "use the item N (from 1) of the spec servers list"),
	}
}

// choice lê as duas flags. As mensagens não repetem o valor dado
// (SPEC-011-09, 11).
func (f serverFlags) choice() (spec.ServerChoice, error) {
	var c spec.ServerChoice
	if f.fs.Changed("server-item") {
		n, err := strconv.Atoi(*f.item)
		if err != nil || n < 1 {
			return c, errors.New("--server-item must be an integer from 1 to the number of servers items")
		}
		c.Item = n
	}
	for _, it := range *f.vars {
		k, v, ok := strings.Cut(it, "=")
		switch {
		case !ok:
			return c, errors.New("invalid --server-var: use name=value")
		case k == "":
			return c, errors.New("invalid --server-var: the name is empty")
		case v == "":
			return c, fmt.Errorf("invalid --server-var %s: the value is empty", line(k))
		}
		if c.Vars == nil {
			c.Vars = map[string]string{}
		}
		if _, dup := c.Vars[k]; dup {
			return c, fmt.Errorf("--server-var %s given more than once", line(k))
		}
		c.Vars[k] = v
	}
	return c, nil
}

// serverChoice lê as flags e recusa --server junto delas (SPEC-011-06).
func (f serverFlags) serverChoice(server string) (spec.ServerChoice, error) {
	c, err := f.choice()
	if err == nil && server != "" && !c.Empty() {
		err = errors.New("use --server or --server-var/--server-item, not both")
	}
	return c, err
}
