package cli

import (
	"fmt"
	"strings"
)

type flagDef struct {
	name   string
	short  string
	value  any
	usage  string
	isBool bool
}

func parseArgs(args []string, flags []flagDef) (positionals []string, err error) {
	i := 0
	for i < len(args) {
		arg := args[i]
		if strings.HasPrefix(arg, "--") {
			name := arg[2:]
			if idx := strings.Index(name, "="); idx >= 0 {
				val := name[idx+1:]
				name = name[:idx]
				found := false
				for _, f := range flags {
					if f.name == name && !f.isBool {
						*(f.value.(*string)) = val
						found = true
						break
					}
				}
				if !found {
					return nil, fmt.Errorf("unknown flag: --%s", name)
				}
			} else {
				found := false
				for _, f := range flags {
					if f.name == name {
						if f.isBool {
							*(f.value.(*bool)) = true
						} else {
							i++
							if i >= len(args) {
								return nil, fmt.Errorf("flag --%s requires a value", name)
							}
							*(f.value.(*string)) = args[i]
						}
						found = true
						break
					}
				}
				if !found {
					return nil, fmt.Errorf("unknown flag: --%s", name)
				}
			}
		} else if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			for j := 1; j < len(arg); j++ {
				name := string(arg[j])
				found := false
				for _, f := range flags {
					if f.short == name {
						if f.isBool {
							*(f.value.(*bool)) = true
						} else {
							i++
							if i >= len(args) {
								return nil, fmt.Errorf("flag -%s requires a value", name)
							}
							*(f.value.(*string)) = args[i]
						}
						found = true
						break
					}
				}
				if !found {
					return nil, fmt.Errorf("unknown flag: -%s", name)
				}
			}
		} else {
			positionals = append(positionals, arg)
		}
		i++
	}
	return positionals, nil
}
