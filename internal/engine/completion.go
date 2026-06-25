package engine

import (
	"fmt"
	"os"
)

const bashCompletion = `
_logrefract_completions() {
    local cur prev opts
    COMPREPLY=()
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    opts="-filter -exclude -has -map -sample -pretty -no-color -color -version -input -output -C -before -after -highlight -count -completion"

    case "${prev}" in
        -input|-output)
            COMPREPLY=( $(compgen -f -- "${cur}") )
            return 0
            ;;
        -completion)
            COMPREPLY=( $(compgen -W "bash zsh" -- "${cur}") )
            return 0
            ;;
    esac

    if [[ ${cur} == -* ]] ; then
        COMPREPLY=( $(compgen -W "${opts}" -- "${cur}") )
        return 0
    fi
}
complete -F _logrefract_completions logrefract
`

const zshCompletion = `
#compdef logrefract

_logrefract() {
    local -a opts
    opts=(
        '-filter[Include logs matching key=value]'
        '-exclude[Hide logs matching key=value]'
        '-has[Include logs containing a specific key]'
        '-map[Map field names to custom names]'
        '-sample[Process only a percentage of logs]'
        '-pretty[Indent nested JSON values]'
        '-no-color[Disable ANSI colors]'
        '-color[Force ANSI colors]'
        '-version[Show version information]'
        '-input[Read from file instead of stdin]'
        '-output[Write to file instead of stdout]'
        '-C[Show context lines before and after match]'
        '-before[Show context lines before match]'
        '-after[Show context lines after match]'
        '-highlight[Highlight terms in output]'
        '-count[Output total match count only]'
        '-completion[Generate shell completion script (bash, zsh)]'
    )

    _arguments -s : $opts
}

_logrefract "$@"
`

func handleCompletion(shell string) {
	switch shell {
	case "bash":
		fmt.Print(bashCompletion)
	case "zsh":
		fmt.Print(zshCompletion)
	default:
		os.Stderr.WriteString("error: unsupported shell for completion (use bash or zsh)\n")
		os.Exit(1)
	}
	os.Exit(0)
}
