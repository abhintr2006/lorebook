# Story Weaver AI

🧠 PROJECT IDEA (simple explanation)

📌 Title:

AI Story Generator with Memory

💡 Concept:

This system generates stories using AI and remembers past story content to maintain:

 character consistency

 plot continuity

 logical storytelling

👉 Unlike basic generators, it does not forget previous story parts

🧪 PROTOTYPE (what your app looks like)

🖥️ Screen Layout

-----------------------------------
| 🧠 AI Story Generator           |
-----------------------------------
| [ User Input Box ]              |
| "Start a story..."              |
-----------------------------------
| [Generate]  [New Story]         |
-----------------------------------
| Generated Story Output          |
| (multi-paragraph story)         |
-----------------------------------

🔄 User Flow

User types:

Start a story about a lost king

 AI generates story

User continues:

Continue the story with a dragon

 AI uses previous story memory
👉 continues SAME story (not new one)

🧠 Internal Working Prototype

User Input
    ↓
Frontend (HTML/JS)
    ↓
Backend (FastAPI)
    ↓
Memory System (SQLite)
    ↓
LLM (AI Model)
    ↓
Response → UI

⚙️ HOW YOUR SYSTEM WORKS

Step 1: Input

User enters text

Step 2: Memory Retrieval

System fetches last 5 story parts:

SELECT story FROM database

Step 3: Prompt Creation

System builds:

Previous story + new user input

Step 4: AI Generation

AI generates context-aware story

Step 5: Save Memory

New story is stored for future use

🧩 KEY FEATURES (say this in viva)

✅ 1. Context Awareness

 Uses previous story parts

 avoids random outputs

✅ 2. Persistent Memory

 Stored in database

 survives multiple requests

✅ 3. Interactive Storytelling

 User controls story direction

✅ 4. Simple Architecture

 Frontend + Backend + AI + Database

🆚 DIFFERENCE FROM NORMAL AI

Normal GeneratorYour SystemNo memoryHas memoryNew story each timeContinues storyInconsistentConsistent

🎯 PROBLEM STATEMENT

Traditional AI story generators:

 forget past context

 create inconsistent narratives

👉 Your system solves this by:
introducing memory-based storytelling

🏆 OBJECTIVE

 Build AI system that:

 remembers story

 maintains continuity

 improves user experience

🔧 TECHNOLOGIES USED

 Frontend: HTML, CSS, JavaScript

 Backend: FastAPI

 Database: SQLite

 AI: OpenAI API

📊 LIMITATIONS (say honestly)

 Memory limited to last few entries

 No deep character understanding

 Depends on API

👉 (Examiners like honesty)

This project was built with [Lovable](https://lovable.dev).

## Build with Lovable

Continue developing this project in the [Lovable editor](https://lovable.dev/projects/a63cc2ee-9a76-4df8-bf03-f4758945fdaa).

- **Ship faster**: describe what you want to build and Lovable handles the code.
- **Stay in sync**: every change made in Lovable is committed straight to this repository.
- **Full ownership**: this code is yours. Push to `main` on GitHub and your changes sync back into Lovable, ready for your next prompt.

## Development

Prefer working locally? You need Node.js and npm — [install with nvm](https://github.com/nvm-sh/nvm#installing-and-updating).

```sh
git clone <this-repository-url>
cd <repository-name>
npm i
npm run dev
```
