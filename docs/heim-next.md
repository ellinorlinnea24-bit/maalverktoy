# heim: the library and the dictionary, switched together

Two new programs, `tenar` and `slaaupp-bin`, from #38's `511f67d`. **They must be
switched in one step.** The library now asks the dictionary about foreign
words, and the dictionary before this one has no answer to that. The script
stops both, swaps both and starts both, and it undoes both.

No books, settings or routes change, and the books are not read again. The
library and the dictionary are away for some seconds.

- **Wiktionary** is asked once for each word, by the dictionary alone, for
  English and other foreign words too. The words it refuses are queued and
  fetched later, three a minute.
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
  on in the same way.
- A big book takes long: the grammar has about 18,000 words, which is ten
  hours or more. Putting the book back stops it.

## 1. Before

    rsync -a .context/stop-next/ heim:stop-next/
    ssh heim 'chmod -R go= ~/stop-next; bash ~/stop-next/heim-swap.sh try'

`ok`. It changes nothing. The sums:

    slaaupp-bin  present  28110a9ccecf2a42b7cd4b53a135375ab564df63d26d2994e34c61659912eaf4
                 new      92558bec62dd1ae64ec8d0decb18d86485fd0096c567ade2689137dd25ec5921
    tenar        present  637db1ed7aae11ff7c3be3bc0e4d2768ab05410931cc4cf42b4595688845cd7e
                 new      e76d279572989e6ca342dd58fe130260e3ad4a76aa07e510947337111668f8b7

To build them again, with go1.24.1:

    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
      -buildvcs=false -o tenar ./cmd/tenar     # and ./cmd/slaaupp

## 2. The switch

    ssh heim 'bash ~/stop-next/heim-swap.sh up'

It can wait a minute for vakt. It ends with `foreign words: ok` and `up`.
If a program does not start, or the two don't fit each other, it takes both
back by itself and says so.

`Wiktionary rests` instead of `ok` means that Wiktionary refused just then.
The programs fit, and this asks once more, after a minute:

    ssh heim 'bash ~/stop-next/heim-swap.sh foreign'

**Check**

    M=https://matrix.tail3b07b9.ts.net
    B=https://bibliotek.tail3b07b9.ts.net
    code() { curl -s -o /dev/null -w '%{http_code} %{redirect_url}\n' \
      -H 'Accept: text/html' "$@"; }
    code $B/kort                        # 303 to $B/login?to=%2Fkort
    code $B/api/v1/library              # 401
    code $M/bibliotek/kort              # 410
    code $M/bibliotek/api/v1/library    # 401

Then the user:

- opens an **English article** and presses a word they have not pressed
  before: it is explained in English, from Wiktionary;
- presses a word in a Norwegian book, as before;
- marks a small book «Ta med». After two minutes:

      ssh heim 'cd ~; ls -l .local/share/tenar/ahead.json
        grep "paa fyrehand" utplassering/maalverktoy/tenar.logg | tail -1'

  The file is there, and the line says how many words are in the queue.

## Back

    ssh heim 'bash ~/stop-next/heim-swap.sh back'

It takes **both** back, and never one alone. They are kept in
`~/rollback/before.e76d2795/`. The programs before don't know `ahead.json`, so
the file can stay. To try once more, move that folder out of the way first.
