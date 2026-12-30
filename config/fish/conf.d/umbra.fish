# Umbra: PATH for user-level tools and mise shims, cached init, ergonomics, hints, and hotkeys (ADR 0067, ADR 0068, ADR 0070).
# Personal overrides go in ~/.config/fish/conf.d/local.fish (never managed by Umbra).
fish_add_path ~/.local/bin ~/.local/share/mise/shims

set -l _umbra_cfg (set -q XDG_CONFIG_HOME; and echo $XDG_CONFIG_HOME; or echo ~/.config)
set -l _umbra_cache (set -q XDG_CACHE_HOME; and echo $XDG_CACHE_HOME; or echo ~/.cache)
set -l _umbra_state (set -q XDG_STATE_HOME; and echo $XDG_STATE_HOME; or echo ~/.local/state)

if test -f "$_umbra_state/umbra/mode"
    set -gx UMBRA_MODE (string trim < "$_umbra_state/umbra/mode")
end
if type -q bat
    set -gx MANPAGER "bat -l man -p"
end
if type -q delta; and test -f "$_umbra_cfg/umbra/git/delta.gitconfig"
    set -gx GIT_PAGER "delta --config $_umbra_cfg/umbra/git/delta.gitconfig"
end

if status is-interactive
    set -l _umbra_sc "$_umbra_cache/umbra/shell"
    if test -s "$_umbra_sc/mise.fish"
        source "$_umbra_sc/mise.fish"
    else if type -q mise
        mise activate fish | source
    end
    if test -s "$_umbra_sc/starship.fish"
        source "$_umbra_sc/starship.fish"
    else if type -q starship
        starship init fish | source
    end
    if test -s "$_umbra_sc/zoxide.fish"
        source "$_umbra_sc/zoxide.fish"
    else if type -q zoxide
        zoxide init fish | source
    end
    if test -s "$_umbra_sc/carapace.fish"
        source "$_umbra_sc/carapace.fish"
    else if type -q carapace
        carapace _carapace fish | source
    end

    # Non-shadowing ergonomics (never shadows ls, cat, rm, cp, mv, grep, or find).
    if type -q eza
        abbr -a -- ll 'eza -la --icons --git'
        abbr -a -- la 'eza -la --icons'
        abbr -a -- lt 'eza --tree --level=2 --icons'
    else
        abbr -a -- ll 'ls -la'
        abbr -a -- la 'ls -A'
    end
    abbr -a -- g git
    if type -q lazygit
        abbr -a -- lg lazygit
    end
    if type -q pnpm
        abbr -a -- pn pnpm
    end
    function mkcd --description 'Create a directory and cd into it'
        mkdir -p -- $argv[1]; and cd -- $argv[1]
    end

    # Pre-load <1 ms command hints rendered via muted fish_right_prompt while typing token 1.
    set -g _umbra_hint_keys
    set -g _umbra_hint_vals
    set -l _umbra_hints_file "$_umbra_cache/umbra/cmd-hints.tsv"
    if test -r "$_umbra_hints_file"
        while read -l line
            set -l parts (string split -m 1 \t -- $line)
            if test (count $parts) -eq 2
                set -a _umbra_hint_keys $parts[1]
                set -a _umbra_hint_vals $parts[2]
            end
        end < "$_umbra_hints_file"
    end

    if not functions -q fish_right_prompt
        function fish_right_prompt --description 'Muted command description hint while typing token 1'
            set -l buf (commandline -b)
            if not string length -q -- $buf; or string match -q '* *' -- $buf
                return
            end
            if test (string length -- $buf) -lt 2
                return
            end
            set -l idx (contains -i -- $buf $_umbra_hint_keys)
            if test -n "$idx"
                set_color brblack
                echo -n "$_umbra_hint_keys[$idx] · $_umbra_hint_vals[$idx]"
                set_color normal
                return
            end
            set -l best_i ""
            set -l best_len 0
            set -l n (count $_umbra_hint_keys)
            for i in (seq 1 $n)
                set -l k $_umbra_hint_keys[$i]
                if string match -q -- "$buf*" $k
                    set -l kl (string length -- $k)
                    if test -z "$best_i"; or test $kl -lt $best_len
                        set best_i $i
                        set best_len $kl
                    end
                end
            end
            if test -n "$best_i"
                set_color brblack
                echo -n "$_umbra_hint_keys[$best_i] · $_umbra_hint_vals[$best_i]"
                set_color normal
            end
        end
    end

    # Spotlight cheatsheet hotkey: Alt+Space (if available), Alt+/, and Ctrl+/ insert without executing.
    if type -q umbra
        function _umbra_spotlight --description 'Open Umbra Spotlight cheatsheet and insert command'
            set -l pick (umbra cheat --insert </dev/tty)
            if test -n "$pick"
                commandline -r -- $pick
            end
            commandline -f repaint
        end
        if not bind | string match -rq '^bind (-M \S+ )?(\\e |\'\\e \')'
            bind \e\  _umbra_spotlight
        end
        bind \e/ _umbra_spotlight
        bind \x1f _umbra_spotlight
    end
end
