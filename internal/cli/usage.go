package cli

import (
	"fmt"
	"io"
)

func printUsageTo(w io.Writer) {
	fmt.Fprintln(w, `usage: labyrinth [-v | --version] [-h | --help]
       labyrinth init
       labyrinth new <title> --brief <text> --desc <text> [-p <project>] [--effort <level>]
       labyrinth list [-s <state>] [-b | --branches] [-a | --all] [-h | --hide <status>...] [--json] [-p <project>]
       labyrinth projects [--json]
       labyrinth show <task> [--json] [-p <project>]
       labyrinth set <task> [--title <t>] [--brief <b>] [--effort <level>] [-p <project>]
       labyrinth edit <task> [-p <project>]
       labyrinth state <task> <filed|started|implemented|merged|indexed|deleted|deferred|failed|undefined> [-p <project>]
       labyrinth attach <task> <branch-ref> [--commit <hash>] [-p <project>]
       labyrinth defer <task> [-p <project>]
       labyrinth delete <task> [-p <project>]
       labyrinth index <task> [-p <project>]
       labyrinth prune [<task>...] [-p <project>]
       labyrinth branches [-p <project>]
       labyrinth grade [task...] [-d | --default | -b | --branch <ref>] [--json] [-p <project>]
       labyrinth completions <bash|zsh|fish>
       labyrinth completions install [bash|zsh|fish]
       labyrinth version
       labyrinth help

run 'labyrinth help' for this message`)
}
