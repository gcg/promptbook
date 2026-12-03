(() => {
  const PROMPTS = {
    auth: {
      title: "Fix auth race condition",
      agent: "@claude",
      status: "open",
      steps: [
        "Reproduce concurrent token refresh deadlock",
        "Guard session map with RWMutex",
        "Run go test -race ./auth/..."
      ],
      activity: [
        { time: "14:02", actor: "@user", text: "created prompt" },
        { time: "14:05", actor: "@claude", text: "updated — narrowed repro to token refresh" }
      ]
    },
    pagination: {
      title: "Add pagination to list endpoint",
      agent: "@agy",
      status: "open",
      steps: [
        "Support cursor and limit query params in store",
        "Return next_cursor in --json output",
        "Add table-driven boundary tests with t.TempDir()"
      ],
      activity: [
        { time: "09:14", actor: "@user", text: "created prompt (due tmrw 09:00)" },
        { time: "09:30", actor: "@agy", text: "assigned to agy queue" }
      ]
    },
    ratelimit: {
      title: "Audit rate-limit headers",
      agent: "@human",
      status: "open",
      issue: "",
      steps: [
        "Verify Retry-After header propagation on 429",
        "Document backoff behavior in README.md",
        "Check local-only .promptbook/.gitignore state"
      ],
      activity: [
        { time: "11:20", actor: "@user", text: "created unassigned prompt" }
      ]
    },
    oauthplan: {
      title: "Plan: Add OAuth PKCE flow",
      agent: "@claude",
      status: "active",
      issue: "issue #42 · open",
      steps: [
        "Generate S256 code verifier & challenge in auth client",
        "Mirror plan status updates to GitHub issue #42",
        "Verify callback state validation with table-driven tests"
      ],
      activity: [
        { time: "10:05", actor: "@claude", text: "created plan linked to #42" },
        { time: "10:12", actor: "@claude", text: "activated — implementing PKCE verifier" }
      ]
    }
  };

  const SKILL_TARGETS = {
    claude: "~/.claude/skills/promptbook/SKILL.md",
    agy: "~/.gemini/config/skills/promptbook/SKILL.md",
    gemini: "~/.gemini/skills/promptbook/SKILL.md",
    codex: "~/.codex/skills/promptbook/SKILL.md",
    cursor: "~/.cursor/skills/promptbook/SKILL.md",
    opencode: "~/.config/opencode/skills/promptbook/SKILL.md"
  };

  const SHOTS = {
    dark: {
      src: "assets/tui-dark.png",
      alt: "Promptbook Charm TUI in dark mode showing active and completed plans, multi-priority tasks, and rendered Markdown preview with live GitHub issue badge",
      caption: "Split-pane overview with active & completed plans, multi-priority tasks, and live GitHub issue badges.",
      narrow: false
    },
    light: {
      src: "assets/tui-light.png",
      alt: "Promptbook Charm TUI in light mode showing active and completed plans, multi-priority tasks, due dates, and rendered Markdown task preview",
      caption: "Adapts automatically to your terminal or tmux ANSI 0–15 light theme — including over SSH.",
      narrow: false
    },
    plans: {
      src: "assets/tui-plans-dark.png",
      alt: "Promptbook Charm TUI filtered to implementation plans showing 4 active plans, 5 completed plans, and a plan checklist with live GitHub issue status",
      caption: "Dedicated filter:plans view with book badges, active/completed lifecycle states, and live GitHub issue status.",
      narrow: false
    },
    editor: {
      src: "assets/tui-editor-dark.png",
      alt: "Promptbook in-app Markdown editor showing live inline syntax highlighting for headings, lists, inline code, and fenced Go blocks",
      caption: "Built-in Markdown editor with live inline syntax highlighting, priority selector, and agent autocomplete — never spawns $EDITOR.",
      narrow: false
    },
    narrow: {
      src: "assets/tui-narrow-dark.png",
      alt: "Promptbook Charm TUI in narrow 74-column tmux split single-pane layout showing open and completed tasks and plans",
      caption: "Collapses cleanly into a single-pane list below 110 columns for narrow vertical tmux splits beside your coding agent.",
      narrow: true
    }
  };

  // Copy buttons
  document.querySelectorAll("[data-copy]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const text = btn.getAttribute("data-copy") || "";
      const orig = btn.textContent;
      try {
        await navigator.clipboard.writeText(text);
        btn.textContent = "Copied";
      } catch {
        btn.textContent = "Copy failed";
      }
      setTimeout(() => {
        btn.textContent = orig;
      }, 1600);
    });
  });

  // Interactive TUI prompt preview switcher
  const items = Array.from(document.querySelectorAll(".prompt-item"));
  const titleEl = document.getElementById("preview-title");
  const agentEl = document.getElementById("preview-agent");
  const statusEl = document.getElementById("preview-status");
  const issueEl = document.getElementById("preview-issue");
  const stepsEl = document.getElementById("preview-steps");
  const activityEl = document.getElementById("preview-activity");

  function selectPrompt(index) {
    const item = items[index];
    if (!item || !titleEl) return;
    const id = item.getAttribute("data-prompt-id");
    const data = PROMPTS[id];
    if (!data) return;

    items.forEach((el, i) => {
      const active = i === index;
      el.classList.toggle("is-active", active);
      el.setAttribute("aria-selected", active ? "true" : "false");
      const textSpan = el.querySelector(".prompt-text");
      if (textSpan) {
        const clean = textSpan.textContent.replace(/^>\s*/, "");
        textSpan.textContent = active ? `> ${clean}` : clean;
      }
    });

    titleEl.textContent = data.title;
    agentEl.textContent = data.agent;
    statusEl.textContent = data.status;
    if (issueEl) {
      if (data.issue) {
        issueEl.textContent = data.issue;
        issueEl.hidden = false;
      } else {
        issueEl.textContent = "";
        issueEl.hidden = true;
      }
    }

    stepsEl.textContent = "";
    data.steps.forEach((step) => {
      const li = document.createElement("li");
      li.textContent = step;
      stepsEl.appendChild(li);
    });

    activityEl.textContent = "";
    data.activity.forEach((entry) => {
      const li = document.createElement("li");
      const t = document.createElement("span");
      t.className = "log-time";
      t.textContent = entry.time;
      const a = document.createElement("span");
      a.className = "log-actor";
      a.textContent = entry.actor;
      li.append(t, " ", a, " ", entry.text);
      activityEl.appendChild(li);
    });
  }

  items.forEach((item, idx) => {
    item.addEventListener("click", () => selectPrompt(idx));
    item.addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown" || e.key === "j") {
        e.preventDefault();
        const next = (idx + 1) % items.length;
        selectPrompt(next);
        items[next].focus();
      } else if (e.key === "ArrowUp" || e.key === "k") {
        e.preventDefault();
        const prev = (idx - 1 + items.length) % items.length;
        selectPrompt(prev);
        items[prev].focus();
      }
    });
  });

  // Agent skill target tabs
  const skillTabs = Array.from(document.querySelectorAll("[data-skill-target]"));
  const skillCmdEl = document.getElementById("skill-cmd");
  const skillPathEl = document.getElementById("skill-path");
  const skillCopyBtn = document.getElementById("skill-copy-btn");

  skillTabs.forEach((tab) => {
    tab.addEventListener("click", () => {
      const target = tab.getAttribute("data-skill-target");
      if (!target || !SKILL_TARGETS[target]) return;

      skillTabs.forEach((t) => {
        const active = t === tab;
        t.classList.toggle("is-active", active);
        t.setAttribute("aria-selected", active ? "true" : "false");
      });

      const cmd = `promptbook skill install --target=${target}`;
      if (skillCmdEl) skillCmdEl.textContent = cmd;
      if (skillPathEl) skillPathEl.textContent = SKILL_TARGETS[target];
      if (skillCopyBtn) skillCopyBtn.setAttribute("data-copy", cmd);
    });
  });

  // TUI screenshot gallery switcher
  const shotTabs = Array.from(document.querySelectorAll("[data-shot]"));
  const shotImg = document.getElementById("tui-shot-img");
  const shotCaption = document.getElementById("tui-shot-caption");
  const shotFigure = document.getElementById("tui-shot-figure");

  shotTabs.forEach((tab) => {
    tab.addEventListener("click", () => {
      const mode = tab.getAttribute("data-shot");
      const shot = mode ? SHOTS[mode] : null;
      if (!shot || !shotImg) return;

      shotTabs.forEach((t) => {
        const active = t === tab;
        t.classList.toggle("is-active", active);
        t.setAttribute("aria-selected", active ? "true" : "false");
      });

      shotImg.src = shot.src;
      shotImg.alt = shot.alt;
      if (shotCaption && shot.caption) {
        shotCaption.textContent = shot.caption;
      }
      if (shotFigure) {
        shotFigure.classList.toggle("is-narrow", Boolean(shot.narrow));
      }
    });
  });
})();
