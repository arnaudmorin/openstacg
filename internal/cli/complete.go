package cli

import (
	"fmt"
	"strings"
)

func (a *App) completion(args []string) int {
	shell := "bash"
	if len(args) > 0 {
		shell = args[0]
	}
	s, ok := map[string]string{"bash": bashCompletion, "fish": fishCompletion, "zsh": zshCompletion}[shell]
	if !ok {
		fmt.Fprintf(a.Stderr, "%s unknown shell %q: use bash, fish or zsh\n", a.paint(red+bold, "Error:"), shell)
		return 2
	}
	fmt.Fprint(a.Stdout, s)
	return 0
}

// completeWords prints the candidates for the last word, given the words
// typed after the program name. It never calls an API.
func (a *App) completeWords(words []string, desc bool) {
	if len(words) == 0 {
		return
	}
	cur, prev := words[len(words)-1], words[:len(words)-1]
	var cmdWords []string
	var cmd *Cmd
	var pending *Flag
	for i := 0; i < len(prev); i++ {
		w := prev[i]
		pending = nil
		if strings.HasPrefix(w, "-") && len(w) > 1 {
			f, ok := lookup(flagsOf(cmd), strings.SplitN(w, "=", 2)[0])
			if ok && f.takesValue() && f.Implicit == "" && !strings.Contains(w, "=") {
				if i == len(prev)-1 {
					pending = &f
				}
				i++
			}
			continue
		}
		if cmd == nil {
			cmdWords = append(cmdWords, w)
			cmd = registry[strings.Join(cmdWords, " ")]
		}
	}

	type cand struct{ word, help string }
	var out []cand
	switch {
	case pending != nil:
		for _, c := range pending.Choices {
			out = append(out, cand{c, ""})
		}
	case strings.HasPrefix(cur, "-"):
		for _, f := range flagsOf(cmd) {
			out = append(out, cand{"--" + f.Name, f.Help})
		}
	case cmd == nil:
		seen := map[string]bool{}
		for _, name := range matching(append(append([]string{}, cmdWords...), cur)) {
			w := strings.Fields(name)[len(cmdWords)]
			if seen[w] {
				continue
			}
			seen[w] = true
			help := ""
			if c := registry[strings.Join(append(append([]string{}, cmdWords...), w), " ")]; c != nil {
				help = c.Help
			}
			out = append(out, cand{w, help})
		}
	}
	for _, c := range out {
		if !strings.HasPrefix(c.word, cur) {
			continue
		}
		if desc {
			fmt.Fprintf(a.Stdout, "%s\t%s\n", c.word, c.help)
		} else {
			fmt.Fprintln(a.Stdout, c.word)
		}
	}
}

func flagsOf(c *Cmd) []Flag {
	if c == nil {
		return globalFlags
	}
	return append(c.allFlags(), globalFlags...)
}

// No candidate means a positional argument: the shells fall back to files.
const bashCompletion = `_openstacg()
{
  local IFS=$'\n'
  COMPREPLY=( $(openstacg __complete "${COMP_WORDS[@]:1:COMP_CWORD-1}" "${COMP_WORDS[COMP_CWORD]}" 2>/dev/null) )
}
complete -o default -F _openstacg openstacg
`

const fishCompletion = `function __openstacg_complete
    set -l tokens (commandline -opc)
    set -e tokens[1]
    set -l cur (commandline -ct)
    set -l out (openstacg __complete-desc $tokens "$cur" 2>/dev/null)
    if test (count $out) -eq 0
        __fish_complete_path "$cur"
    else
        printf '%s\n' $out
    end
end
complete -c openstacg -f -a '(__openstacg_complete)'
`

const zshCompletion = `#compdef openstacg
_openstacg() {
  local -a out descs
  local line IFS=$'\n'
  out=($(openstacg __complete-desc "${(@)words[2,CURRENT-1]}" "${words[CURRENT]}" 2>/dev/null))
  if (( ${#out} == 0 )); then
    _files
    return
  fi
  for line in $out; do
    descs+=("${${line%%$'\t'*}//:/\\:}:${line#*$'\t'}")
  done
  _describe -t commands openstacg descs
}
if [ "$funcstack[1]" = "_openstacg" ]; then
  _openstacg "$@"
else
  compdef _openstacg openstacg
fi
`
