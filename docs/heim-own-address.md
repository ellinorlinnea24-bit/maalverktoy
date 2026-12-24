# The library at bibliotek.tail3b07b9.ts.net: heim

About 10 minutes; the library and Nøklar are each away for a few seconds.
One flag is new: `-own-address`. The shared address, the phones and
`-accounts` go on as they are, so this does not need `heim-noklar.md`
first, and works the same after it.

The name itself is there already: a Tailscale node with Funnel to framfor,
which for now sends it on to the shared address.

## 1. The user first

The library's owner must be let in at Nøklar: step 1 in `heim-noklar.md`.
Otherwise Nøklar tells them they have no access.

## 2. The secret

On heim, in one go, so that it is never shown:

    cd ~/noklar && umask 077
    ./noklar new-secret > ~/s.txt
    SOCK=$HOME/noklar/data/check.sock
    SECRET=$(grep -oE '[A-Za-z0-9_-]{43}' ~/s.txt | head -1)
    HASH=$(grep -oE '\b[0-9a-f]{64}\b' ~/s.txt | head -1)
    L=https://bibliotek.tail3b07b9.ts.net/bibliotek
    jq -n --arg u "$L" --arg s "$SECRET" --arg k "$SOCK" \
      '{url:$u, noklar:"https://matrix.tail3b07b9.ts.net/noklar",
        socket:$k, secret:$s}' > ~/noklar/bibliotek-own.json
    cp -p noklar.json noklar.json.before-own
    jq --arg h "$HASH" --arg u "$L" '(.services[]
      | select(.id=="bibliotek")) += {url:($u+"/"),
        return:[$u+"/login/done"], secret:$h}' \
      noklar.json.before-own > noklar.json
    rm ~/s.txt

Then start Nøklar again; `noklar/health` answers `ok`.

## 3. The library

Build as in `heim-noklar.md`, step 3, with this branch merged into what
runs there. In `~/vakt.sh`, after the line with `-accounts`:

    LCMD+=" -own-address $HOME/noklar/bibliotek-own.json"

The log says `login: at https://bibliotek… through Nøklar`.

## 4. framfor, last

    bibliotek.tail3b07b9.ts.net/bibliotek · http://127.0.0.1:8064
    bibliotek.tail3b07b9.ts.net/ · https://bibliotek.tail3b07b9.ts.net/bibliotek · send

`/bibliotek` at the shared address stays: old links, the phones, and what
a browser has saved there and not sent yet.

## 5. Check

    B=https://bibliotek.tail3b07b9.ts.net/bibliotek
    curl -sI -H 'Accept: text/html' $B/kort        # 303 to login?to=…
    curl -sI "$B/login?to=%2Fkort"                 # 303 to authorize
    curl -s -o /dev/null -w '%{http_code}\n' $B/api/v1/library    # 401

Then the user opens it, and comes in without a tap if they are signed in
at Nøklar.

## Going back

framfor's two lines first, then the flag, then `noklar.json.before-own`.

## What is different there

- A session lasts a day and is renewed unseen. Taking someone's access
  away at Nøklar works within a day, not within 10 seconds. «Fjern» on
  «Lesarar» at the shared address works at once.
- «Logg ut» ends the session here and goes to Nøklar's page, where one
  logs out of the rest.
- Settings, and books kept for reading offline, belong to the address:
  they are chosen once more. Cards, marks and reading places follow.
