# tolkaasen

Parses Ivar Aasen's *Norsk Ordbog* (1873) into the file the `aasen` source
of `slaaupp` reads.

```sh
mkdir -p bøker/ordbok
curl -o bøker/ordbok/norsk_ordbog_aasen.pdf \
  https://projetbabel.org/document/norsk_ordbog_aasen.pdf
go run ./cmd/tolkaasen
```

That writes `bøker/ordbok/aasen-tolka.ndjson` (8 MB, about 43,000
articles) in a few seconds. `pdftohtml` must be installed; it comes with
poppler (`brew install poppler`). `-inn` and `-ut` choose other files. With
`-inn`, an XML file made by `pdftohtml -xml -i` works too, and then poppler
is not needed.

Both files are kept out of git (`/bøker/ordbok/` in `.gitignore`).

## The source

The PDF (6.5 MB, 1463 pages) is the electronic edition from 1997: typed in
at the University of Oslo, proofread by Det Norske Samlaget. It is real
text, so there is no OCR. Its preface says to expect about one small error
on every other page, and that the spelling follows the 1873 edition.

Known differences from the printed book:

- The sign for «that is» is often written `etc.`
- Old Norse œ has become æ in italics.
- A search and replace once turned `g. N` into `G.N`, as in
  `BerG.Nordl.` The parser puts that right.

## How it is parsed

The typography carries the structure:

| In the book | Field |
|---|---|
| bold in the left margin | `ord`, `variantar` |
| `(oo)`, `(i’)`, `(Gaanga)` after it | `uttale` |
| `m.`, `v.n.`, `adj.` | `slag`, `kjønn` |
| `(er, te)`, `(fer, for, faret)` | `hovudformer`, `bøying` |
| `(Fl. Augo)` | `bøying` |
| `1,` or `2,` after the class | `homograf` |
| the word after `G.N.` | `etymon` |
| `Hard.`, `Sdm.`, `B. Stift` | `målføre` |
| `s. Tull`, `= Tull` | `vis_til` |
| the rest | `tyding` |

- A bold word inside an article that has its own word class gets an article
  of its own, with `vis_til` back to where it stands: «Gøymslegods» under
  «Gøymsla». Its id ends in `.2`, `.3` and so on. The text stays in the
  first article too.
- «Hus-kjering» also gets the variant «Huskjering».
- `etymon` is left out after `Jf.`, for phrases, and when the Old Norse
  word begins with another sound: then it is most likely another word.
- `målføre` leaves out places that only tell where a dialect form is used.
- Aasen's addenda go into the article they belong to, after «Tillæg:».
  New words there, and his list of words from older books, are articles
  with the field `bolk`.
- A word without a class is a noun when it has a capital, since Aasen
  gives nouns one. Otherwise `slag` is `ukjend`; most of those are only
  cross-references.
