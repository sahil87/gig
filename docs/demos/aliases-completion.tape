# Tab completes a shorthand alias, then a contract command refuses it.
Hide
Type `if [ -f /usr/share/bash-completion/bash_completion ]; then source /usr/share/bash-completion/bash_completion; elif command -v brew >/dev/null; then source "$(brew --prefix)/etc/profile.d/bash_completion.sh"; fi; source <(gig completion bash)`
Enter
Sleep 500ms
Show
Type "gig qu"
Tab
Sleep 1s
Enter
Sleep 1s
Type "gig who quick"
Enter
Sleep 750ms
