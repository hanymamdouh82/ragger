# RAGGer

A simple RAG-based indexing and NLP search for Markdown files

## How to build and install

```sh 
make build
make install
```

## How to use 

**index files**

```sh 
ragger index-files -d /path/to/markdown/dir
```

**search indexed files**

```sh 
ragger search "NLP text to search" -d /path/to/markdown/dir
```

## Notes:

- `.` is supported, you can run from local dir and pass `-d .` to use current dir
- index database is saved into target dir under name `.raggerdb`

