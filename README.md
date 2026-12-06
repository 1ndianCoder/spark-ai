# ✨ Spark AI

A friendly AI chat app for your Mac that runs **on your own computer**. It's a customised build of
[Ollama](https://github.com/ollama/ollama)'s open-source app, with extra features added.

> Spark AI is an independent project. It is **not** made by, or connected with, Ollama.
> "Ollama" is a trademark of its owners and is only used here to say what this is built on.

## What's new in Spark AI

- **Skills:** type `/` in a chat to pick a skill (writing help, sheet music and more)
- **Memory:** it remembers things you tell it, and you can see or delete them in Settings
- **Your files (local models only):** it can read files in your home folder and save new ones to
  `Documents/AI Files`. Cloud models are **never** given your files.
- **Run code and make zips** in a safe sandbox with no internet
- **Games:** Wordle, Hangman and a playable word search with bonus words
- **Sheet music:** songs shown as real notes on a stave
- **Calculator:** exact answers to maths, so small models don't get it wrong
- **Reads text in pictures**, even with models that can't see images
- **Web search** that still works without an Ollama account
- **See-through dark window**
- **Spark Lens:** press **⌘⌥⌃Space** anywhere and your screen shrinks into a frame with an AI helper beside it. Ask "what should I press to…?" and a glowing ring shows the button (local vision models only; the picture never leaves your Mac)

Every extra (files, windows, code) is **off until you turn it on** in Settings.

## Install

1. Download **Spark AI.dmg** from the [Releases](../../releases) page.
2. Open it and drag **Spark AI** onto **Applications**.
3. The first time, macOS will say it can't check the app (it isn't signed by Apple). Click **Done**,
   then go to **System Settings → Privacy & Security**, scroll down and click **Open Anyway**.
4. Download a model inside the app (for example `gemma3`) and start chatting.

Needs an Apple Silicon Mac (M1 or newer) with macOS 14 or later.

## Build it yourself

You need Go and Node.js. Copy `Contents/Resources` from an official Ollama.app into `engine/`, then:

```sh
./build-custom.sh          # makes dist/Spark AI.app
./build-custom.sh install  # also installs it to /Applications
./make-dmg.sh              # makes dist/Spark AI.dmg
```

## Licence

MIT, the same as Ollama. See [LICENSE](LICENSE). The original Ollama code is © Ollama.
