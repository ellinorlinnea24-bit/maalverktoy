# The library moves to bibliotek.tail3b07b9.ts.net: heim

About 15 minutes, in two halves. First the library is at both addresses, and
nobody notices. Then one word in a file sends people on from the old one.
The library and Nøklar are each away for a few seconds.

One flag is new: `-own-address`. `-accounts` and the phones go on as they
are, and `heim-noklar.md` is not needed.

The name is there already: a Tailscale node with Funnel to framfor, which
for now sends it on to the old address. Never copy `~/tilstand.conf` to
heim: heim's copy is newer.

## 1. Look

    ssh heim 'O=$(basename ~/.local/share/tenar/access/readers/*.json .json)
      jq --arg o "$O" ".accounts[\$o].owner" ~/noklar/data/accounts.json
      curl -s http://127.0.0.1:8738/noklar/health; echo
      ls ~/.local/share/tenar/access/invites | wc -l
      sha256sum ~/utplassering/maalverktoy/bin/tenar'

`true`: the user is Nøklar's owner. If not, stop, and see step 1 in
`heim-noklar.md`. `ok`. `0`: no open invites; a link made here is dead
after the move. The last one is the binary to go back to.

## 2. The secret, in Nøklar

On heim, in one go, so that it is never shown:

    cd ~/noklar && umask 077
    ./noklar new-secret > ~/s.txt
    SOCK=$HOME/noklar/data/check.sock
    SECRET=$(grep -oE '[A-Za-z0-9_-]{43}$' ~/s.txt | head -1)
    HASH=$(grep -oE '\b[0-9a-f]{64}$' ~/s.txt | head -1)
    L=https://bibliotek.tail3b07b9.ts.net/bibliotek
    jq -n --arg u "$L" --arg s "$SECRET" --arg k "$SOCK" \
      '{url:$u, noklar:"https://matrix.tail3b07b9.ts.net/noklar",
        socket:$k, secret:$s, moved:false}' > bibliotek-own.json
    cp -p noklar.json noklar.json.before-own
    jq --arg h "$HASH" --arg u "$L" '(.services[]
      | select(.id=="bibliotek")) += {url:($u+"/"),
        return:[$u+"/login/done"], secret:$h}' \
      noklar.json.before-own > noklar.json
    rm ~/s.txt
    tmux kill-session -t =noklar; ~/vakt.sh
    curl -s http://127.0.0.1:8738/noklar/health      # ok

## 3. The library, at both addresses

On the Mac, on this branch. If heim's library is newer than
`leseliste-heim` (2f1d293), merge what runs there first.

    go vet ./... && go test ./...
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
      go build -trimpath -buildvcs=false -o /tmp/tenar-new ./cmd/tenar
    shasum -a 256 /tmp/tenar-new
    scp /tmp/tenar-new heim:utplassering/maalverktoy/bin/tenar-new

In `~/vakt.sh`, after the line with `-accounts` (copy the file first,
`cp -p ~/vakt.sh ~/vakt.before-own`):

    LCMD+=" -own-address $HOME/noklar/bibliotek-own.json"

    ssh heim 'bash -n ~/vakt.sh && cd ~/utplassering/maalverktoy/bin &&
      sha256sum tenar-new && cp -p tenar tenar.before-own &&
      chmod +x tenar-new && mv tenar-new tenar &&
      tmux kill-session -t =grammatik; ~/vakt.sh
      sleep 3; grep login: ../tenar.logg | tail -2'

The log says `login: at https://bibliotek… through Nøklar`.

## 4. framfor

Two lines in place of the two that send the new name away (snoggvev,
`helloellinor/framfor-library`):

    bibliotek.tail3b07b9.ts.net/bibliotek · http://127.0.0.1:8064
    bibliotek.tail3b07b9.ts.net/ · https://bibliotek.tail3b07b9.ts.net/bibliotek · send

`/bibliotek` at the old address stays on 8064, for good. Never `send` it:
marks and answers made offline lie in the browser under that address, and
only a page there can read them.

    B=https://bibliotek.tail3b07b9.ts.net/bibliotek
    curl -sI -H 'Accept: text/html' $B/kort        # 303 to login?to=…
    curl -sI "$B/login?to=%2Fkort"                 # 303 to authorize
    curl -s -o /dev/null -w '%{http_code}\n' $B/api/v1/library    # 401

**Then the user opens the new address**, and sees their books and cards.
Go on only when they have.

## 5. The move

    ssh heim 'cd ~/noklar && umask 077 &&
      jq ".moved = true" bibliotek-own.json > own.new &&
      mv own.new bibliotek-own.json &&
      tmux kill-session -t =grammatik; ~/vakt.sh'

    M=https://matrix.tail3b07b9.ts.net/bibliotek
    curl -s -H 'Accept: text/html' $M/kort | grep data-to   # the new one
    curl -s -o /dev/null -w '%{http_code}\n' $M/api/v1/library     # 401

A page at the old address answers 410 with a small page in it. That one
sends what the browser holds, and then goes on to the same page at the new
address. Svar still opens the library, with the token it has.

The user opens the old address once in **every browser they have read
offline in**. Nothing is lost if they wait: it lies there until they do.

## Going back

- From step 5: the same command with `false`. The new address stays.
- All of it: `moved` to `false`, framfor's two lines as they were, then

      ssh heim 'cp -p ~/vakt.before-own ~/vakt.sh
        cd ~/utplassering/maalverktoy/bin && cp -p tenar.before-own t &&
        mv t tenar && tmux kill-session -t =grammatik; ~/vakt.sh'

  and last `noklar.json.before-own`, with Nøklar started again.

## What is different there

- A session lasts a day and is renewed unseen. Taking someone's access
  away at Nøklar works within a day.
- «Logg ut» ends the session here and goes to Nøklar's page, where one
  logs out of the rest.
- Theme, font, size, dictionary, pencil and sound are chosen once more, and
  books for reading offline saved once more. Cards, marks, notes, the shelf
  and reading places are the server's, and are there.
