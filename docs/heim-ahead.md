# heim: words looked up ahead, and the ribbons

One new `tenar`, from #38's `3857e06`. Everything else on heim stays: the
dictionary's program is byte for byte the one that runs, and no books,
settings or routes change. The library is away for some seconds, and the
books are not read again.

- **«Ta med»**: the words of a book that is taken along are looked up ahead,
  one by one, with two seconds' rest and without Wiktionary. Pressing a word
  then answers at once, and without the net.
- **The ribbons** hang straight down from a leaning book, and start at the
  edge of the page in an open one.
- The new icons are still left out.

## New: ahead.json

`tenar` makes `~/.local/share/tenar/ahead.json` itself, within a minute or so
of the first answer. Nothing is to be copied.

- It holds only looked-up words, and can be made again.
- The queue is in memory. After a restart it goes on when the reader next
  opens the library in the browser where the book is taken along (it asks at
  most every ten minutes). Books that are taken along already start then.
- If the dictionary fails ten times in a row, `tenar` stops asking, and goes
  on in the same way. So the dictionary should be up.
- A big book takes long: the grammar has about 18,000 words, which is ten
  hours or more. Putting the book back stops it.

## 1. Before

    rsync -a .context/stop-ahead/ heim:stop-ahead/
    ssh heim 'chmod -R go= ~/stop-ahead
      bash ~/stop-ahead/heim-swap.sh try'

`ok`. It changes nothing. The sums:

    present  637db1ed7aae11ff7c3be3bc0e4d2768ab05410931cc4cf42b4595688845cd7e
    new      c3646d237c30239cab1cb4401430c03745a28293095b8dae87ab05fe8059c007

To build it again, with go1.24.1:

    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
      -buildvcs=false -o tenar ./cmd/tenar

## 2. The swap

    ssh heim 'bash ~/stop-ahead/heim-swap.sh up'

It can wait a minute for vakt, and ends with `up`. If the new one does not
start, it goes back by itself and says so.

**Check**

    M=https://matrix.tail3b07b9.ts.net
    B=https://bibliotek.tail3b07b9.ts.net
    code() { curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' \
      -H 'Accept: text/html' "$@"; }
    code $B/kort                        # 303 to $B/login?to=%2Fkort
    code $B/api/v1/library              # 401
    code $M/bibliotek/kort              # 410
    code $M/bibliotek/api/v1/library    # 401

Then the user marks a small book «Ta med», and after two minutes:

    ssh heim 'cd ~; ls -l .local/share/tenar/ahead.json
      grep "paa fyrehand" utplassering/maalverktoy/tenar.logg | tail -1'

The file is there, and the line says how many words are in the queue.

## Back

    ssh heim 'bash ~/stop-ahead/heim-swap.sh back'

The program before is in `~/rollback/tenar-before.ahead/`. It does not know
`ahead.json`, so the file can stay. To try once more, move that folder out of
the way first.
