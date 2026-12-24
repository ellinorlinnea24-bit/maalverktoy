# The tables in this folder

`nn.gz`, `nb.gz` and `da.gz` are counts of word classes, word endings
and class sequences, made with `../train.go` from the training parts of
three Universal Dependencies treebanks. The tables are adapted material
and are shared under the same licence as the treebanks:
Creative Commons Attribution-ShareAlike 4.0 International,
<https://creativecommons.org/licenses/by-sa/4.0/>.

- `nn.gz`: UD Norwegian-Nynorsk,
  <https://github.com/UniversalDependencies/UD_Norwegian-Nynorsk>.
  From the Norwegian Dependency Treebank, National Library of Norway and
  the University of Oslo; converted by Lilja Øvrelid.
- `nb.gz`: UD Norwegian-Bokmaal,
  <https://github.com/UniversalDependencies/UD_Norwegian-Bokmaal>.
  From the same treebank; converted by Ingerid Løyning Dale, Per Erik
  Solberg and Andre Kåsen, building on Lilja Øvrelid's work.
- `da.gz`: UD Danish-DDT,
  <https://github.com/UniversalDependencies/UD_Danish-DDT>.
  From the Danish Dependency Treebank; by Anders Johannsen, Héctor
  Martínez Alonso and Barbara Plank.

Changes: only words seen twice or more and endings seen five times or
more are kept, in lower case, with the UD classes mapped to the classes
the dictionaries use.
