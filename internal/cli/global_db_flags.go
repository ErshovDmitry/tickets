package cli

import (
	"fmt"
	"strings"
)

type dbCLIFlags struct {
	db     string
	config string
	as     string
}

func newDBCLIFlags(f globalFlags) dbCLIFlags {
	return dbCLIFlags{db: f.db, config: f.config, as: f.as}
}

func dbFlags(args []string, leading dbCLIFlags) (dbCLIFlags, []string, error) {
	out := leading
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasEq, ok := parseDBFlag(a)
		if !ok {
			rest = append(rest, a)
			continue
		}
		if !hasEq {
			v, next, err := flagValue(args, i, name)
			if err != nil {
				return dbCLIFlags{}, nil, err
			}
			val = v
			i = next
		}
		if val == "" {
			return dbCLIFlags{}, nil, fmt.Errorf("ticket: flag %s requires a non-empty value", name)
		}
		if err := out.setFlag(name, val); err != nil {
			return dbCLIFlags{}, nil, err
		}
	}
	return out, rest, nil
}

func parseDBFlag(a string) (name, val string, hasEq, ok bool) {
	for _, n := range []string{"--db", "--config", "--as"} {
		if a == n {
			return n, "", false, true
		}
		if strings.HasPrefix(a, n+"=") {
			return n, strings.TrimPrefix(a, n+"="), true, true
		}
	}
	return "", "", false, false
}

func (f *dbCLIFlags) setFlag(name, val string) error {
	var dst *string
	switch name {
	case "--db":
		dst = &f.db
	case "--config":
		dst = &f.config
	case "--as":
		dst = &f.as
	}
	if *dst != "" {
		return fmt.Errorf("ticket: duplicate flag %s", name)
	}
	*dst = val
	return nil
}
