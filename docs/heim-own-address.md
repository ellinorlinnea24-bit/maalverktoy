# The library at the root of bibliotek.tail3b07b9.ts.net: heim

Heim has had the library at both addresses since 24 December, at the new one
under `/bibliotek`. This takes that away, and has the old address send
people on.

Order: **1 Nøklar, 2 the library, 3 framfor straight after.** Between 2 and 3
nobody can sign in at the new address: they get «Prøv att», and nothing is
lost. The phones and the old address answer all the time, but for the seconds
the library starts. 4 is the dictionary, and can be done any time before
framfor puts it at the root.

- **Go back 3 first, then 2.** 1 can stay: it allows both addresses.
- vakt runs every fifth minute. Do step 2 in between.
- Never copy `~/tilstand.conf` to heim: heim's copy is newer.

On the Mac, for the checks:

    M=https://matrix.tail3b07b9.ts.net
    B=https://bibliotek.tail3b07b9.ts.net
    code() { curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' \
      -H 'Accept: text/html' "$@"; }

## 0. Before

    ssh heim 'sha256sum ~/utplassering/maalverktoy/bin/tenar
      sha256sum ~/utplassering/slaaupp/slaaupp-bin'
    code $M/bibliotek/login; code $M/bibliotek/api/v1/library

`406d04b0…` and `0060f023…`. If not, someone has deployed since: merge what
runs there first. 200 and 401.

## 1. Nøklar's settings (Nøklar's worker)

The link becomes `$B/`, and both `$B/login/done` and
`$B/bibliotek/login/done` are allowed. `~/noklar/bibliotek-own.json` is left
alone: the library that runs now can't start with an address without a path.

**Check**

    A=$(printf 'A%.0s' {1..43})
    Q="service=bibliotek&state=x&challenge=$A"
    code "$M/noklar/authorize?$Q&return=$B/login/done"
    code "$M/noklar/authorize?$Q&return=$B/bibliotek/login/done"

303 to `/noklar/login`, twice. 400: the settings did not take.

## 2. The library

On the Mac, on this branch:

    go vet ./... && go test ./...
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
      -buildvcs=false -o /tmp/tenar-new ./cmd/tenar
    shasum -a 256 /tmp/tenar-new
    scp /tmp/tenar-new heim:utplassering/maalverktoy/bin/tenar-new

With go1.24.1 the sum is
`3616fde6452dc93ae033fa559c8386ab009781ada84c9aec6d5870570747d9e9`.

On heim, the file and the binary together:

    cd ~/utplassering/maalverktoy/bin && sha256sum tenar-new
    cp -p tenar tenar.before-root && chmod +x tenar-new
    own() { (cd ~/noklar && umask 077 &&
      jq --arg u "$1" --argjson m "$2" '.url = $u | .moved = $m' \
        bibliotek-own.json > own.new && mv own.new bibliotek-own.json); }
    own https://bibliotek.tail3b07b9.ts.net true &&
      mv tenar-new tenar && tmux kill-session -t =grammatik; ~/vakt.sh

**Check**, after some seconds:

    ssh heim 'grep login: ~/utplassering/maalverktoy/tenar.logg | tail -1
      stat -c %a ~/noklar/bibliotek-own.json
      curl -s -o /dev/null -w "%{http_code} %{redirect_url}\n" \
        -H "Host: bibliotek.tail3b07b9.ts.net" -H "Accept: text/html" \
        http://127.0.0.1:8064/kort'
    code $M/bibliotek/kort; code $M/bibliotek/api/v1/library
    curl -s -H 'Accept: text/html' $M/bibliotek/kort | grep -o 'data-to="[^"]*"'

`login: at https://bibliotek.tail3b07b9.ts.net through Nøklar`, `600`, and
303 to `/login?to=%2Fkort` with no `/bibliotek`. 410 and 401.
`data-to="https://bibliotek.tail3b07b9.ts.net/kort"`.

Signed out, `$M/bibliotek/sw.js` still sends to the login (401 to a browser's
worker), and that is fine. The worker a browser has asks the net first, so it
lets the 410 page through, and that page takes the worker and its pages away.
On a net slower than four seconds it may show its old copy that once.

**Back**, on heim, after framfor's (`own` as above):

    own https://bibliotek.tail3b07b9.ts.net/bibliotek false
    cd ~/utplassering/maalverktoy/bin && cp -p tenar.before-root t &&
      mv t tenar && tmux kill-session -t =grammatik; ~/vakt.sh

The file goes back with the binary: the old one stops at an address without
a path. The new one takes both.

## 3. framfor (Nøklar's worker), straight after

    bibliotek.tail3b07b9.ts.net/ · http://127.0.0.1:8064
    bibliotek.tail3b07b9.ts.net/bibliotek · https://bibliotek.tail3b07b9.ts.net · send · kapp

The old `/bibliotek` without a host stays on 8064, for good. Never `send` it:
what was made offline lies in the browser under that address, and only a page
there can read it.

**Check**

    code $B/kort                               # 303 to $B/login?to=%2Fkort
    code "$B/login?to=%2Fkort"                 # 303 to authorize
    code "$B/bibliotek/kort?x=1"               # 307 to $B/kort?x=1
    code $B/sw.js; code $B/api/v1/library      # 303, 401
    code $M/bibliotek/kort                     # 410
    code $M/bibliotek/api/v1/library           # 401

Then the user, in the browser they read in:

- opens `$B/` and sees their books and cards;
- opens an old link, `$M/bibliotek/…`, and lands on that page at the root.

And the phone: open Svar and let it fetch, then

    ssh heim 'grep phone- ~/.local/share/tenar/api.log | tail -3'

shows it just now, with 200.

The user opens the old address once in **every browser they have read
offline in**. Nothing is lost if they wait: it lies there until they do.
Books can be saved for offline reading at the new address from now on.

**Back:** the two lines as they were, then step 2's.

## 4. The dictionary

From `helloellinor/ordbok-root` (6c13639), on top of what heim runs (#39)
and its fix for `/kjede` (5edb7d3). A build from this branch would take
`/kjede` away. `-grunn /ordbok` stays: the
library asks there.

    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
      -buildvcs=false -o /tmp/slaaupp-new ./cmd/slaaupp
    scp /tmp/slaaupp-new heim:utplassering/slaaupp/slaaupp-new

The sum is
`fe3e94e4b2960c52b1d0bbf1af8f6675c67be4f5de86b6724753a6a68663eb5d`.
On heim:

    cd ~/utplassering/slaaupp && sha256sum slaaupp-new &&
      cp -p slaaupp-bin slaaupp-bin.before-root && chmod +x slaaupp-new &&
      mv slaaupp-new slaaupp-bin && tmux kill-session -t =slaaupp; ~/vakt.sh

**Check**

    O=https://ordbok.tail3b07b9.ts.net/ordbok
    curl -s $O/ | grep -c "'strom?ord='"                       # 1
    curl -s -m 5 "$O/strom?ord=hest" | head -1                 # event: byrja
    ssh heim 'curl -s "http://127.0.0.1:8091/ordbok/kjede?ord=hus" | head -c 60'

**Back:** the same with `cp -p slaaupp-bin.before-root t && mv t slaaupp-bin`.

## What is different at the new address

- A session lasts a day and is renewed unseen. Taking someone's access
  away at Nøklar works within a day.
- «Logg ut» ends the session here and goes to Nøklar's page, where one
  logs out of the rest.
- Theme, font, size, dictionary, pencil and sound are chosen once more, and
  books for reading offline saved once more. Cards, marks, notes, the shelf
  and reading places are the server's, and are there.
