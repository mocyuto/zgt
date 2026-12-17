# Additional Conventions Beyond the Built-in Functions

As this project's AI coding tool, you must follow the additional conventions
below, in addition to the built-in functions.

# Always Rules

- Always update both `README.md` and `README_ja.md` whenever you modify any commands.
- Always update `skills/zgt-usage/SKILL.md` in the root directory whenever you modify any commands. (Note: exclude other paths like `.claude/skills`)
- Write test cases wherever possible
- Always write pull request titles, descriptions, and comments in English (not only for draft PRs).
- Never edit generated files (`AGENTS.md`, `CLAUDE.md`, `.agents/skills/`, `.claude/skills/`) directly. Edit sources under `.rulesync/` and run `mise run rulesync`.
