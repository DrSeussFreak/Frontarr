# Books and Comics

Frontarr does not have a reader. You cannot open a book, an ebook or a comic and read it here. What it can do is help you keep track of them, and play audiobooks.

## In plain words

| You want to | Can Frontarr do it? |
|---|---|
| Read an ebook or a comic | No |
| Listen to an audiobook | Yes. See [Audiobooks](Audiobooks.md) |
| Ask for a new author or book | Yes, through Readarr (owner) |
| See how many comic series you have and how many issues are missing | Yes, through Mylar3 (owner) |

## How to use it

### Books, through Readarr

The owner connects Readarr on the Connections page (see [Connections and arr apps](Connections-and-Arr-Apps.md)). After that:

- On the web, the add-titles page offers **Books**. You search for an author, pick the quality and folder, and choose whether to **Start searching for it**.
- Readarr's queue and calendar are included with the other apps'.
- In an audiobook library, an author or book page shows what Readarr knows, such as how many of the author's books you have.
- There is no "choose a release" for Readarr. You cannot pick the exact download yourself.

### Comics, through Mylar3

Mylar3 is a connection only. The Connections page shows the number of comic series and what is missing (wanted issues and annuals). You cannot search for or add comics from Frontarr, and there is no queue for it.

### Ebooks in Audiobookshelf

Frontarr only plays sound from Audiobookshelf. An item with no sound files has nothing to listen to, and Frontarr cannot open it.

## Details

- These connections are for the owner.
- Mylar3 can be connected directly or through [BackTrackarr](BackTrackarr.md). If the API key is wrong, Frontarr says Mylar3 refused it.
- Readarr in a music library only shows where it knows the artist as an author.

## Limits

No reading of EPUB, PDF, CBZ or any other book or comic file.

## Where it is in the code

`arr.go`, `arrfull.go`, `arr_mylar_test.go`, `abs.go`, `web/arr.js`, `web/app.js`.

## See also

[Audiobooks](Audiobooks.md), [Connections and arr apps](Connections-and-Arr-Apps.md), [BackTrackarr](BackTrackarr.md)

---

[All help pages](README.md)
