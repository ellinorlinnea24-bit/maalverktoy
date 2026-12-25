# heim: one stop for the library, and the dictionary

What goes up, all built from one commit:

- **The library at the root** of bibliotek.tail3b07b9.ts.net, and the old
  address sends people on (`"moved": true`).
- **#38**: «Del 1, kapittel 1» in one heading, the lookup drawer's fixes,
  fonts and scripts fetched once, and an `api.log` with only time, route and
  status.
- **#38's later part**: a lookup answers at once and the slow dictionaries
  after, and one steps through the quotes: ‹ 2 / 5 ›, a swipe, or ← →.
  The next chapter is fetched before the press, and a book scrolls
  evenly in Safari. The new icons are left out until they are approved.
- **Scan errors put right** in six books and the grammar. The books are read
  once, for this and for #38 together.
- **The dictionary** (#39, #42): `/kjede` no longer falls on an empty
  template, and the page can be at the root of an address.

Order: **1 Nøklar, 2 the library, 3 framfor straight after, 4 wait for the
books, 5 the dictionary.** Between 2 and 3 nobody can sign in at the new
address: they get «Prøv att», and nothing is lost.

- **Go back 3 first, then 2.** 1 can stay: it allows both addresses.
- The stops are done by `heim-root.sh` (in docs/). It checks every file
  before and after, keeps what it replaces in `~/rollback`, stays out of
  vakt's way, and goes back by itself if the new program does not start.
- Never copy `~/tilstand.conf` to heim: heim's copy is newer.

## 0. Before

The bundle, with the programs, the files and the lists of sums, is
`.context/stop-root/` in honiara. On the Mac:

    rsync -a .context/stop-root/ heim:stop-root/
    ssh heim 'chmod -R go= ~/stop-root; bash ~/stop-root/heim-root.sh try'
    M=https://matrix.tail3b07b9.ts.net
    B=https://bibliotek.tail3b07b9.ts.net
    code() { curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' \
      -H 'Accept: text/html' "$@"; }
    code $M/bibliotek/login; code $M/bibliotek/api/v1/library

`ok`, 200 and 401. `try` changes nothing. If it names a file, someone has
been there since: stop, and find out who. The programs' sums:

    tenar        637db1ed7aae11ff7c3be3bc0e4d2768ab05410931cc4cf42b4595688845cd7e
    slaaupp-bin  28110a9ccecf2a42b7cd4b53a135375ab564df63d26d2994e34c61659912eaf4

To build them again, with go1.24.1:

    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
      -buildvcs=false -o tenar ./cmd/tenar     # and ./cmd/slaaupp

## 1. Nøklar's settings (Nøklar's worker)

The link becomes `$B/`, and both `$B/login/done` and
`$B/bibliotek/login/done` are allowed. `~/noklar/bibliotek-own.json` is left
alone: the library that runs now can't start with an address without a path.
Step 2 changes it.

**Check**

    A=$(printf 'A%.0s' {1..43})
    Q="service=bibliotek&state=x&challenge=$A"
    code "$M/noklar/authorize?$Q&return=$B/login/done"
    code "$M/noklar/authorize?$Q&return=$B/bibliotek/login/done"

303 to `/noklar/login`, twice. 400: the settings did not take.

## 2. The library

    ssh heim 'bash ~/stop-root/heim-root.sh library'

It can wait a minute for vakt, then stops the library for some seconds, and
ends with `up: framfor now`. **Go on to 3 at once.** Do not start the library
again before step 4 is done.

**Check**

    code $M/bibliotek/kort; code $M/bibliotek/api/v1/library    # 410, 401
    curl -s -H 'Accept: text/html' $M/bibliotek/kort |
      grep -o 'data-to="[^"]*"'      # …bibliotek.tail3b07b9.ts.net/kort

**Back**, after framfor's: `ssh heim 'bash ~/stop-root/heim-root.sh
library-back'`. The program, the books, the grammar, their ids and the
address file as they were. Newer marks, cards and reading places stay. The
catalogue comes back too, so the books need not be read again, and so do
the lookups remembered before the stop. To try once
more, move `~/rollback/reader-before.root` out of the way first.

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
    code $B/api/v1/library                     # 401
    code $M/bibliotek/kort                     # 410
    code $M/bibliotek/api/v1/library           # 401

**Back:** the two lines as they were, then step 2's.

## 4. The books are read

    ssh heim 'bash ~/stop-root/heim-root.sh books
      cd ~/.local/share/tenar; grep -c "\"file\":\"12.2 " catalog.json
      grep -c "\"file\":\"11.2 " catalog.json; tail -2 api.log'

`101 bøker nye i katalogen, … s`, after about 40 seconds. At least 1, then
0. The new lines in `api.log` look like
`2026-12-24T08:10:03+01:00 /api/v1/library 200`.

Then the user, in the browser they read in:

- opens `$B/` and sees their books and cards;
- opens an old link, `$M/bibliotek/…`, and lands on that page at the root;
- sees that the marks in the books that were put right sit on their words;
- presses a word, opens «Sitat», and steps with ‹ › and ← →.

And the phone: open Svar and let it fetch, and look at `tail -2 api.log`
again. The six books come anew to it, and the grammar.

The user opens the old address once in **every browser they have read
offline in**. Nothing is lost if they wait: it lies there until they do.
Books can be saved for offline reading at the new address from now on.

Signed out, `$M/bibliotek/sw.js` still sends to the login (401 to a browser's
worker), and that is fine. The worker a browser has asks the net first, so it
lets the 410 page through, and that page takes the worker and its pages away.
On a net slower than four seconds it may show its old copy that once.

## 5. The dictionary

Any time after 0, and before framfor puts it at the root of its address.
`-grunn /ordbok` stays: the library asks there.

    ssh heim 'bash ~/stop-root/heim-root.sh dictionary'

**Check**

    O=https://ordbok.tail3b07b9.ts.net/ordbok
    curl -s $O/ | grep -c "'strom?ord='"             # 1
    curl -s -m 5 "$O/strom?ord=hest" | head -1       # event: byrja
    curl -s "$O/kjede?ord=hus" | head -c 60          # {"ord":"hus",…

And the user looks up `godt` there and steps through the quotes.

**Back:** `ssh heim 'bash ~/stop-root/heim-root.sh dictionary-back'`

## Afterwards

`~/stop-root` holds books. Delete it when the user is content; what was
replaced is still in `~/rollback`.

What is different at the new address:

- A session lasts a day and is renewed unseen. Taking someone's access
  away at Nøklar works within a day.
- «Logg ut» ends the session here and goes to Nøklar's page, where one
  logs out of the rest.
- Theme, font, size, dictionary, pencil and sound are chosen once more, and
  books for reading offline saved once more. Cards, marks, notes, the shelf
  and reading places are the server's, and are there.
