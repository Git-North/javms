def --env --wrapped javms [...args] {
    let javms_executable = "::JAVMS::"

    if ($args | length) > 0 and ($args.0 == "use" or $args.0 == "deactivate") {
        let fd3 = (mktemp)
        let command = $args.0
        let remaining = ($args | skip 1)
        ^$javms_executable $command --fd3 $fd3 ...$remaining
        let exit_code = $env.LAST_EXIT_CODE

        if ($fd3 | path exists) {
            let env_changes = (open $fd3 | lines | split column "\t" op key val)
            for change in $env_changes {
                if $change.op == "SET" {
                    load-env { ($change.key): $change.val }
                } else if $change.op == "UNSET" {
                    hide-env --ignore-errors $change.key
                }
            }
            rm -f $fd3
        }
        if $exit_code != 0 {
            error make --unspanned { msg: "javms error", code: $exit_code }
        }
    } else {
        ^$javms_executable ...$args
    }
}
