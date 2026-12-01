const todoForm = document.getElementById("todo-form");
const todoInput = document.getElementById("todo-input");
const todoList = document.getElementById("todo-list");

const todoMessage = document.getElementById("todo-message");

async function updateTodo(todo, button) {
  button.disabled = true;
  todoMessage.textContent = "";
  try {
    const response = await fetch(`/todos/${todo.id}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ done: !todo.done }),
    });
    if (!response.ok) throw new Error("Failed to update todo");
    await loadTodos();
  } catch (error) {
    console.error(error);
    todoMessage.textContent = "Could not update todo. Please try again.";
  } finally {
    button.disabled = false;
  }
}

async function loadTodos() {
  try {
    const response = await fetch("/todos");

    if (!response.ok) {
      throw new Error("Failed to load todos");
    }

    const todos = await response.json();

    todoList.replaceChildren();

    todos.forEach((todo) => {
      const li = document.createElement("li");
      const text = document.createElement("span");
      text.textContent = todo.text;
      const button = document.createElement("button");
      button.type = "button";
      button.className = "todo-toggle";
      button.textContent = todo.done ? "Done · Undo" : "Mark done";
      li.classList.toggle("completed", todo.done);
      button.setAttribute("aria-label", `${todo.done ? "Reopen" : "Complete"}: ${todo.text}`);
      button.addEventListener("click", () => updateTodo(todo, button));
      li.append(text, button);
      todoList.appendChild(li);
    });
    for (const [list, message] of [[todoList, "No todos yet."]]) {
      if (!list.children.length) {
        const empty = document.createElement("li");
        empty.textContent = message;
        list.appendChild(empty);
      }
    }
  } catch (error) {
    console.error("Error loading todos:", error);
    todoMessage.textContent = "Could not load todos. Please refresh to try again.";
  }
}

todoForm.addEventListener("submit", async (event) => {
  event.preventDefault();

  const text = todoInput.value.trim();

  if (!text) {
    return;
  }

  try {
    const response = await fetch("/todos", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ text }),
    });

    if (!response.ok) {
      throw new Error("Failed to create todo");
    }

    todoInput.value = "";

    await loadTodos();
  } catch (error) {
    console.error("Error creating todo:", error);
    alert("Could not create todo.");
  }
});

loadTodos();

const breakAppButton = document.getElementById("break-app-button");
const healthMessage = document.getElementById("health-message");

breakAppButton.addEventListener("click", async () => {
  breakAppButton.disabled = true;
  healthMessage.innerHTML = "";

  try {
    const response = await fetch("/break", {
      method: "POST",
    });

    if (!response.ok) {
      throw new Error("Could not simulate application failure");
    }

    healthMessage.innerHTML = `
      <strong>System Failure</strong>
      <p>The Todo App is currently unhealthy. Please wait for recovery.</p>
    `;
  } catch (error) {
    console.error("Error breaking application:", error);
    healthMessage.textContent = "Could not trigger application failure.";
    breakAppButton.disabled = false;
  }
});
