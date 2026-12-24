// «Kopier» beside a link or token just made.
for (const button of document.querySelectorAll("[data-copy]")) {
  button.addEventListener("click", async () => {
    const field = button.previousElementSibling;
    field.select();
    try {
      await navigator.clipboard.writeText(field.value);
      button.textContent = "Kopiert";
    } catch (e) { /* the text is selected, ready to copy by hand */ }
  });
}
