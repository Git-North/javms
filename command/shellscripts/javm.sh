javms() {
    local javms_executable="::JAVMS::"

    if [ "$1" = "use" ] || [ "$1" = "deactivate" ]; then
        local fd3
        fd3=$(mktemp)
        local command=$1
        shift

        "$javms_executable" "$command" --fd3 "$fd3" "$@"
        local rc=$?

        if [ -s "$fd3" ]; then
            while IFS=$'\t' read -r op key val || [ -n "$op" ]; do
                [ "$op" = "SET" ] && export "$key=$val"
                [ "$op" = "UNSET" ] && unset "$key"
            done < "$fd3"
        fi

        rm -f "$fd3"
        return $rc
    else
        "$javms_executable" "$@"
        return $?
    fi
}
