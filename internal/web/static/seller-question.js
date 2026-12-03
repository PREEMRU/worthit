for (const question of document.querySelectorAll("[data-seller-question]")) {
  const text = question.querySelector("textarea");
  const button = question.querySelector("button");
  const status = question.querySelector("[role=status]");

  button.hidden = false;
  button.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(text.value);
      status.textContent = "Вопрос скопирован.";
    } catch {
      text.focus();
      text.select();
      status.textContent = "Текст выделен. Скопируйте его.";
    }
  });
}
