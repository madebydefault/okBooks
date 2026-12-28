features:

-> This is an Exercice for my Data strcutre and Algorithm course and Progrmaing with C of course:[
  - Use Merge or Quick Sort as sorting.
  - Use Some Searching algorithm i am thinking of binary search algorithm with binary tree
  - Use some kine of Data structure to store the info of the books (NOT FILES)
  - Queus for making the last thing that you had been reading
]

-> What to Build ?
  - Web server frontend to see the books you have : React/Shadcn
  - Books File opertarot and the DSAs: C
  - Backend web server and Packs handling: Go


1. Upload + Delete + View + Download any book in/from the library
  2. make like a one page App where when X width overflowd that X axis get smaller and Y axis get smaller too whci mean by another meaning zooming out
  2. i can btw like do a scrolling throw
- Divide the page from the Y axis to be good like make "EE SWE ME ..." and label them with a bar 
2. edit the book label name description and color and genre and cover if possible or note...
3. fast search engine i make it from scratch
3. Make it lightweight as possible for fast web server run.

4. Runtime init cleanup:
- Align startup/init directory handling with SQLite: decide whether to keep `data/` or replace it with `db/` in `core/internal/appinit`/config, and make runtime dir checks consistent (DB dir is currently created by `core/internal/database.Open()`).
