# One stop on heim: the library at the root of its own address, the old
# address sending people on, and the books and the grammar with their scan
# errors put right. docs/heim-own-address.md has the order.
#   heim-root.sh try              changes nothing: is all as expected?
#   heim-root.sh library          stop, swap, start (seconds)
#   heim-root.sh books            wait until the books are read (40 s)
#   heim-root.sh library-back     all of it as before
#   heim-root.sh dictionary, dictionary-back
# Beside it lie new/ and two lists: library.txt and dictionary.txt, with
# "present-sum new-sum mode path" on each line, the path from ~.
set -eu
umask 077
S=$(cd "$(dirname "$0")" && pwd)
D=$HOME/.local/share/tenar O=$HOME/noklar/bibliotek-own.json
LOG=$HOME/utplassering/maalverktoy/tenar.logg
R=$HOME/rollback/reader-before.root W=$HOME/rollback/dictionary-before.root
B=https://bibliotek.tail3b07b9.ts.net

sum() { sha256sum "$1" | cut -d' ' -f1; }
# each LIST COMMAND: for every line, with $old $new $mode $path set
each() {
    while read -r old new mode path; do "$2"; done < "$S/$1.txt"
}
right() {
    [ "$(sum "$HOME/$path")" = "$old" ] ||
        { echo "not what was expected on heim: $path"; exit 1; }
    [ "$(sum "$S/new/${path##*/}")" = "$new" ] ||
        { echo "not the right new file: $path"; exit 1; }
}
beside() { # on the same disk, so that mv is one step
    cp "$S/new/${path##*/}" "$HOME/$path.new-root"
    chmod "$mode" "$HOME/$path.new-root"
}
keep() { mkdir -p "$K/$(dirname "$path")"; cp -p "$HOME/$path" "$K/$path"; }
swap() { mv "$HOME/$path.new-root" "$HOME/$path"; }
restore() {
    cp -p "$K/$path" "$HOME/$path.old-root"
    mv "$HOME/$path.old-root" "$HOME/$path"
    rm -f "$HOME/$path.new-root"
}
quiet() { # vakt runs every five minutes: keep out of its way
    while [ $((10#$(date +%M) % 5)) = 4 ] ||
        [ $((10#$(date +%M%S) % 500)) -lt 15 ]; do sleep 5; done
}
answers() { curl -s -o /dev/null -m 2 "$1"; }
stop() { # $1: the tmux session, $2: its address
    tmux kill-session -t "=$1" || true
    for _ in $(seq 100); do answers "$2" || return 0; sleep 0.1; done
    echo "$1 does not stop"; exit 1
}
start() { # $1: the address
    "$HOME/vakt.sh" > /dev/null
    for _ in $(seq 100); do answers "$1" && return 0; sleep 0.2; done
    echo "no answer from $1"; return 1
}
address() { # $1: the library's, $2: moved
    jq --arg u "$1" --argjson m "$2" '.url = $u | .moved = $m' "$O" \
        > "$O.new" && mv "$O.new" "$O"
}
READER=http://127.0.0.1:8064/bibliotek/login
DICTIONARY=http://127.0.0.1:8091/

case ${1-} in
try)
    each library right; each dictionary right
    [ ! -e "$R" ] || { echo "$R is there already"; exit 1; }
    [ "$(jq -r .url "$O")" = "$B/bibliotek" ]
    echo ok ;;
library)
    bash "$0" try
    each library beside
    K=$R; each library keep
    wc -l < "$LOG" > "$R/log-lines"
    quiet; stop grammatik $READER
    mkdir "$R/data"
    for f in "$D"/*; do
        case $f in */api.log*) ;; *) cp -a "$f" "$R/data/" ;; esac
    done
    trap 'echo "going back"; trap - EXIT; bash "$0" library-back' EXIT
    each library swap
    address "$B" true
    start $READER
    trap - EXIT
    echo "up: framfor now, then «books»" ;;
books)
    for _ in $(seq 120); do
        tail -n "+$(($(cat "$R/log-lines") + 1))" "$LOG" |
            grep "bøker nye i katalogen" && exit 0
        sleep 1
    done
    echo "not read after two minutes: look in $LOG"; exit 1 ;;
library-back) # log.jsonl and leseplass.json stay: they are newer
    [ -d "$R/data/ids" ]
    quiet; stop grammatik $READER
    K=$R; each library restore
    address "$B/bibliotek" false
    N=$R/after-$(date +%H%M%S); mkdir "$N"
    mv "$D/ids" "$D/catalog.json" "$N/"
    cp -a "$R/data/ids" "$R/data/catalog.json" "$D/"
    if [ -e "$R/data/uppslag.json" ]; then # answers of the kind it knows
        mv "$D/uppslag.json" "$N/"; cp -a "$R/data/uppslag.json" "$D/"
    fi
    start $READER && echo "back as before" ;;
dictionary)
    each dictionary right
    [ ! -e "$W" ] || { echo "$W is there already"; exit 1; }
    each dictionary beside
    K=$W; each dictionary keep
    quiet; stop slaaupp $DICTIONARY
    trap 'echo "going back"; trap - EXIT; bash "$0" dictionary-back' EXIT
    each dictionary swap
    start $DICTIONARY
    trap - EXIT
    echo up ;;
dictionary-back)
    quiet; stop slaaupp $DICTIONARY; K=$W; each dictionary restore
    start $DICTIONARY && echo "back as before" ;;
*) sed -n '4,10p' "$0"; exit 1 ;;
esac
