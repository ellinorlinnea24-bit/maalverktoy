# The library moves to bibliotek.tail3b07b9.ts.net: heim

About 15 minutes, in four steps, each with its checks and its way back. Until
step 4 nobody is sent anywhere, and the old address works as today.

- **Go back newest step first**: 4, 3, 2, 1. Step 1's way back deletes the
  file that the library of step 2 needs to start, and step 3's, with step 4
  still on, sends people round in a ring.
- Run each command of `library-own.sh` once. A second `framfor` overwrites
  the copy that `framfor-back` needs.
- vakt runs every fifth minute. Do steps 2 and 4 in between.
- Never copy `~/tilstand.conf` to heim: heim's copy is newer.

On the Mac, for the checks:

    M=https://matrix.tail3b07b9.ts.net
    B=https://bibliotek.tail3b07b9.ts.net
    code() { curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' \
      -H 'Accept: text/html' "$@"; }

## 0. Before

    ssh heim 'O=$(basename ~/.local/share/tenar/access/readers/*.json .json)
      jq --arg o "$O" ".accounts[\$o].owner" ~/noklar/data/accounts.json
      ls ~/.local/share/tenar/access/invites | wc -l
      sha256sum ~/utplassering/maalverktoy/bin/tenar
      bash ~/noklar/library-own.sh try'
    code $M/bibliotek/login; code $M/bibliotek/api/v1/library

- `true`: the library's owner is Nøklar's owner. If not, stop.
- `0` open invites. A link made in the library is dead after step 4.
- The binary to go back to: `2ca79e48…` on 24 December. If it is another,
  someone has deployed since: merge what runs there into this branch first.
- `try` shows what steps 1 and 3 will change, and ends with `ok`.
- 200 and 401.

## 1. Nøklar's settings

    ssh heim 'bash ~/noklar/library-own.sh noklar'      # up

A secret, the address people come back to, and Nøklar starts again.

**Check**

    ssh heim 'stat -c "%a" ~/noklar/bibliotek-own.json
      jq -c "del(.secret)" ~/noklar/bibliotek-own.json'
    A=$(printf 'A%.0s' {1..43})
    Q="service=bibliotek&state=x&challenge=$A"
    code "$M/noklar/authorize?$Q&return=$B/bibliotek/login/done"
    code $M/bibliotek/login; code $M/bibliotek/api/v1/library

`600`, and the url, noklar and socket. 303 to `/noklar/login` (400: the
settings did not take). 200 and 401, as before.

**Back:** `ssh heim 'bash ~/noklar/library-own.sh noklar-back'`

## 2. The library, at both addresses

On the Mac, on this branch:

    go vet ./... && go test ./...
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
      -buildvcs=false -o /tmp/tenar-new ./cmd/tenar
    shasum -a 256 /tmp/tenar-new
    scp /tmp/tenar-new heim:utplassering/maalverktoy/bin/tenar-new

With go1.24.1 the sum is 
`406d04b0a0fd7c01773bba19a5b79d49062e78f0b118e0b0f55e3c4458520914`.

On heim, one flag more in vakt, which starts the library:

    cp -p ~/vakt.sh ~/vakt.before-own
    awk '{ print } /LCMD\+=" -accounts / {
      print "    LCMD+=\" -own-address $HOME/noklar/bibliotek-own.json\""
      n++ } END { exit n != 1 }' ~/vakt.before-own > ~/vakt.new &&
      bash -n ~/vakt.new && cat ~/vakt.new > ~/vakt.sh && rm ~/vakt.new
    diff ~/vakt.before-own ~/vakt.sh      # one line more
    cd ~/utplassering/maalverktoy/bin
    sha256sum tenar-new                   # the same sum
    cp -p tenar tenar.before-own && chmod +x tenar-new &&
      mv tenar-new tenar && tmux kill-session -t =grammatik; ~/vakt.sh

**Check**

    ssh heim 'grep login: ~/utplassering/maalverktoy/tenar.logg | tail -2
      curl -s -o /dev/null -w "%{http_code} %{redirect_url}\n" \
        -H "Host: bibliotek.tail3b07b9.ts.net" \
        "http://127.0.0.1:8064/bibliotek/login?to=%2Fkort"'
    code $M/bibliotek/login; code $M/bibliotek/api/v1/library

`login: at https://bibliotek… through Nøklar`. 303 to `/noklar/authorize`.
200 and 401, as before (give it some seconds). Then the phone: open Svar and
let it fetch, and

    ssh heim 'grep phone- ~/.local/share/tenar/api.log | tail -3'

shows it just now, with 200.

**Back**, on heim:

    cat ~/vakt.before-own > ~/vakt.sh
    cd ~/utplassering/maalverktoy/bin && cp -p tenar.before-own t &&
      mv t tenar && tmux kill-session -t =grammatik; ~/vakt.sh

## 3. framfor: the new address serves the library

    ssh heim 'bash ~/noklar/library-own.sh framfor'     # up

The old `/bibliotek` stays on 8064, for good. Never `send` it from framfor:
marks and answers made offline lie in the browser under that address, and
only a page there can read them.

**Check**

    code $B/                                   # 307 to $B/bibliotek/
    code $B/bibliotek/kort                     # 303 to login?to=…
    code "$B/bibliotek/login?to=%2Fkort"       # 303 to authorize
    code $B/bibliotek/api/v1/library           # 401
    code $M/bibliotek/login; code $M/bibliotek/api/v1/library  # 200, 401

**The owner gets in.** The user opens the new address, in the browser where
they are signed in at Nøklar, and sees their books and cards. Then

    ssh heim 'cd ~/.local/share/tenar/access
      O=$(basename readers/*.json .json)
      jq -r --arg o "$O" "select(.phone != true and .account == \$o)
        | .made + \" to \" + .expires" sessions/*.json | sort | tail -2'

shows a session made just now that ends a day later. With more than one
reader file, put the owner's id in `O` by hand.

**Stop here until the user has seen their books there.**

**Back:** `ssh heim 'bash ~/noklar/library-own.sh framfor-back'`. A mark made
offline at the new address then waits in that browser until the address is
the library's again.

## 4. The old address sends people on

    ssh heim 'cd ~/noklar && umask 077 &&
      jq ".moved = true" bibliotek-own.json > own.new &&
      mv own.new bibliotek-own.json &&
      tmux kill-session -t =grammatik; ~/vakt.sh'

**Check**

    curl -s -H 'Accept: text/html' $M/bibliotek/kort | grep -o 'data-to="[^"]*"'
    code $M/bibliotek/kort                     # 410
    code $M/bibliotek/api/v1/library           # 401
    code $B/bibliotek/kort                     # 303

`data-to` is the same page at the new address. The 410 has a small page in
it that sends what the browser holds and then goes on.

- The user opens an old link, and lands on that page at the new address.
- Svar fetches, and `api.log` has it with 200, as in step 2.

The user opens the old address once in **every browser they have read
offline in**. Nothing is lost if they wait: it lies there until they do.

Signed out, `$M/bibliotek/sw.js` still sends to the login (401 to a browser's
worker), and that is fine. The worker a browser has asks the net first, so it
lets the 410 page through, and that page takes the worker and its pages away.
On a net slower than four seconds it may show its old copy that once.

**Back:** the same command with `false`.

## What is different there

- A session lasts a day and is renewed unseen. Taking someone's access
  away at Nøklar works within a day.
- «Logg ut» ends the session here and goes to Nøklar's page, where one
  logs out of the rest.
- Theme, font, size, dictionary, pencil and sound are chosen once more, and
  books for reading offline saved once more. Cards, marks, notes, the shelf
  and reading places are the server's, and are there.
