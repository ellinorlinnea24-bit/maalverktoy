# New programs on heim, switched together: stop all, swap all, start all.
# No other file changes. The sheet beside it says what is new.
#   heim-swap.sh try     changes nothing: is all as expected?
#   heim-swap.sh up      the new ones; goes back by itself if one won't
#                        start, or the two don't fit each other
#   heim-swap.sh back    the ones before, both
# Beside it lie new/ and sums.txt, with "present-sum new-sum path" on each
# line, the path from ~. The dictionary's line is first, then the library's.
set -eu
umask 077
S=$(cd "$(dirname "$0")" && pwd)
K=$HOME/rollback/before.$(cut -d' ' -f2 "$S/sums.txt" | tail -1 | cut -c1-8)
DICTIONARY=http://127.0.0.1:8091/
READER=http://127.0.0.1:8064/bibliotek/login

is() { [ "$(sha256sum "$1" | cut -d' ' -f1)" = "$2" ]; }
# each COMMAND: for every line, with $old $new $path set
each() {
    while read -r old new path; do "$1" || return 1; done < "$S/sums.txt"
}
right() {
    is "$HOME/$path" "$old" || { echo "not as expected: $path"; return 1; }
    is "$S/new/${path##*/}" "$new" ||
        { echo "not the right new file: $path"; return 1; }
}
kept() {
    is "$K/${path##*/}" "$old" || { echo "not kept: $path"; return 1; }
}
keep() { cp -p "$HOME/$path" "$K/"; }
beside() { # on the same disk, so that mv is one step
    cp "$FROM/${path##*/}" "$HOME/$path.next" && chmod 755 "$HOME/$path.next"
}
change() { mv "$HOME/$path.next" "$HOME/$path"; }
quiet() { # vakt runs every five minutes: keep out of its way
    while [ $((10#$(date +%M) % 5)) = 4 ] ||
        [ $((10#$(date +%M%S) % 500)) -lt 15 ]; do sleep 5; done
}
answers() { curl -s -o /dev/null -m 2 "$1"; }
stop() { # $1: the tmux session, $2: its address
    tmux kill-session -t "=$1" || true
    for _ in $(seq 100); do answers "$2" || return 0; sleep 0.1; done
    echo "$1 does not stop"; return 1
}
started() {
    for _ in $(seq 100); do answers "$1" && return 0; sleep 0.2; done
    echo "no answer from $1"; return 1
}
swap() { # $1: the folder with the programs that are to run
    FROM=$1
    each beside || return 1
    quiet
    stop grammatik $READER || return 1 # the library asks the dictionary
    stop slaaupp $DICTIONARY || return 1
    each change || return 1
    "$HOME/vakt.sh" > /dev/null || true
    started $DICTIONARY && started $READER
}
foreign() { # what the library asks the dictionary about a foreign word
    code=$(curl -s -o /dev/null -m 25 -w '%{http_code}' \
        "${DICTIONARY}ordbok/wiktionary?word=kettle" || true)
    case $code in
    200) echo "foreign words: ok" ;;
    503) echo "foreign words: Wiktionary rests; try «foreign» in a minute" ;;
    *) echo "foreign words: $code, the two don't fit"; return 1 ;;
    esac
}

case ${1-} in
try)
    each right
    [ ! -e "$K" ] || { echo "$K is there already"; exit 1; }
    echo ok ;;
up)
    bash "$0" try
    mkdir -p "$K"; each keep
    if swap "$S/new" && foreign; then echo up; exit; fi
    echo "going back"; bash "$0" back; exit 1 ;;
foreign) foreign ;;
back)
    each kept
    swap "$K" && echo "both back as before" ;;
*) sed -n '3,6p' "$0"; exit 1 ;;
esac
