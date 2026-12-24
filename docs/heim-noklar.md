# The library signs in through Nøklar: heim

About 10 minutes, and the library is away for a few seconds. One flag is
new: `-noklar`. Taking it away again puts everything back.

Never copy `~/tilstand.conf` to heim: heim's copy is newer. It needs no
change here.

## 1. The user first

The library's owner must be let in at Nøklar **before** the switch, or they
meet «Denne kontoen har ikkje tilgang.» On 24 December the account had
Gehør and nothing else.

1. They open Nøklar's owner link. Signed in already, they press «Ta imot
   invitasjonen»; if not, «Logg inn med passkey», with the passkey from
   Gehør. Not «Lag konto»: that is a second account. Signing in without the
   link does not make anyone the owner.

   A link lasts seven days. Nøklar can't make one while it runs, so for a
   new one it is away for a moment, and vakt starts it again:

       ssh heim 'tmux kill-session -t =noklar; cd ~/noklar &&
         ./noklar invite-owner NAME; ~/vakt.sh'

2. Check that Nøklar's owner is the library's:

       ssh heim 'cd ~/.local/share/tenar/access/readers
         for f in *.json; do a=${f%.json}
           echo "library owner: $(jq .owner $f)," \
             "Nøklar owner: $(jq --arg a "$a" \
             ".accounts[\$a].owner" ~/noklar/data/accounts.json)"
         done'

   One line, `true` and `true`. Anything else: stop here.

## 2. Look

    ssh heim 'curl -s http://127.0.0.1:8738/noklar/health; echo
      ls -l ~/noklar/data/check.sock
      tmux list-panes -t =grammatik -F "#{pane_start_command}"
      grep -n "LCMD" ~/vakt.sh'

`ok`, a socket, and the same command in tmux and in vakt.

## 3. Build, on the Mac

heim's library is often newer than this branch. Merge this branch into what
runs there now, or the switch takes something away. Then

    go vet ./... && go test ./...
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
      go build -trimpath -o /tmp/tenar-new ./cmd/tenar

The books are read from disk on heim, and none go in the binary.

    scp /tmp/tenar-new heim:utplassering/maalverktoy/bin/tenar-new

## 4. The switch

In `~/vakt.sh`, after the line with `-accounts`, add one:

    LCMD+=" -noklar $HOME/noklar/data/check.sock"

Leave `-accounts`: it is not used beside `-noklar`, and is the way back.
vakt starts the library again itself, with the same command, so nothing
has to be typed twice:

    ssh heim 'cp -p ~/vakt.sh ~/vakt.before-noklar'
    # edit, then
    ssh heim 'bash -n ~/vakt.sh && cd ~/utplassering/maalverktoy/bin &&
      cp -p tenar tenar.before-noklar && chmod +x tenar-new &&
      mv tenar-new tenar && tmux kill-session -t =grammatik; ~/vakt.sh'

## 5. Check

    ssh heim 'grep "login:" ~/utplassering/maalverktoy/tenar.logg |
      tail -2'

`login: Nøklar, at …/check.sock` and `login: -accounts is not used`.

    B=https://matrix.tail3b07b9.ts.net
    curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' \
      -H 'Accept: text/html' $B/bibliotek/kort
    curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' \
      "$B/bibliotek/login?to=%2Fkort"
    curl -s -o /dev/null -w '%{http_code}\n' $B/bibliotek/api/v1/library

- 303 to `/bibliotek/login?to=%2Fkort`
- 303 to `/noklar/login?to=%2Fbibliotek%2Fkort`
- 401

Then, with the user:

- Svar still opens the library, with the token it has.
- In the browser they sign in once more, with the same passkey. Their books
  and cards are there, and «Lesarar» has «Tilgang» on it.

## Going back

    ssh heim 'cp -p ~/vakt.before-noklar ~/vakt.sh
      tmux kill-session -t =grammatik; ~/vakt.sh'

The new binary without the flag is the old login. Browser sessions from
before still work, and so do the phone tokens made in the library. A phone
that signed in through Nøklar is out until the flag is back. The old binary
is `bin/tenar.before-noklar`, if it is needed too.

## After

- A friend gets one link, from «Tilgang» at Nøklar, with «Bibliotek»
  ticked. Taking the tick away shuts them out within 10 seconds.
- Gehør's sign-in code (`-accounts`, `login.html`, `login.js`) can go in a
  PR of its own when this has run for a while.
