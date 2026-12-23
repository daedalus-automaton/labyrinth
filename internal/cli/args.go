package cli

import (
	"fmt"
	"strings"
)

type flagDef struct {
	name    string
	short   string
	value   any
	usage   string
	isBool  bool
	isMulti bool
}

// setStringFlag stores a string flag value; multi flags accumulate every
// occurrence instead of overwriting the previous one.
func setStringFlag(f *flagDef, val string) {
	if f.isMulti {
		s := f.value.(*[]string)
		*s = append(*s, val)
		return
	}
	*(f.value.(*string)) = val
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
						setStringFlag(&f, val)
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
							setStringFlag(&f, args[i])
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
							setStringFlag(&f, args[i])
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
