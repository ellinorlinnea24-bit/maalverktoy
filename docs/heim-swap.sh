# One new tenar on heim: stop, swap, start (seconds). No other file
# changes. The sheet beside it says what is new.
#   heim-swap.sh try     changes nothing: is all as expected?
#   heim-swap.sh up      the new one; goes back by itself if it won't start
#   heim-swap.sh back    the one before
# Beside it lie the new tenar and sums.txt: "present-sum new-sum name",
# where name is the folder in ~/rollback the present one is kept in.
set -eu
umask 077
S=$(cd "$(dirname "$0")" && pwd)
P=$HOME/utplassering/maalverktoy/bin/tenar
read -r old new name < "$S/sums.txt"
K=$HOME/rollback/$name
READER=http://127.0.0.1:8064/bibliotek/login

is() { [ "$(sha256sum "$1" | cut -d' ' -f1)" = "$2" ]; }
quiet() { # vakt runs every five minutes: keep out of its way
    while [ $((10#$(date +%M) % 5)) = 4 ] ||
        [ $((10#$(date +%M%S) % 500)) -lt 15 ]; do sleep 5; done
}
answers() { curl -s -o /dev/null -m 2 $READER; }
swap() { # $1: the file that is to run
    cp "$1" "$P.next" && chmod 755 "$P.next" || return 1
    quiet
    tmux kill-session -t =grammatik || true
    for _ in $(seq 100); do answers || break; sleep 0.1; done
    if answers; then echo "tenar does not stop"; return 1; fi
    mv "$P.next" "$P" || return 1
    "$HOME/vakt.sh" > /dev/null
    for _ in $(seq 100); do answers && return 0; sleep 0.2; done
    echo "no answer from $READER"; return 1
}

case ${1-} in
try)
    is "$P" "$old" || { echo "another tenar runs on heim"; exit 1; }
    is "$S/tenar" "$new" || { echo "not the right new tenar"; exit 1; }
    [ ! -e "$K" ] || { echo "$K is there already"; exit 1; }
    echo ok ;;
up)
    bash "$0" try
    mkdir -p "$K"; cp -p "$P" "$K/tenar"
    if swap "$S/tenar"; then echo up; exit; fi
    echo "going back"; bash "$0" back; exit 1 ;;
back)
    is "$K/tenar" "$old" || { echo "no tenar to go back to"; exit 1; }
    swap "$K/tenar" && echo "back as before" ;;
*) sed -n '3,5p' "$0"; exit 1 ;;
esac
