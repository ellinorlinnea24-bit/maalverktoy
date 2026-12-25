// The reading list. The form works without this file; here the list
// answers at once.
(function () {
  "use strict";

  // The row is there from the press, and its line fills while the
  // server fetches the article. Then the real list takes its place.
  function addRow(address) {
    var row = document.createElement("li"), host = address;
    try { host = new URL(address).host.replace(/^www\./, ""); }
    catch (e) { /* the server says what is wrong with it */ }
    row.className = "article-coming";
    row.innerHTML = '<span class="ball ring"></span>' +
      '<span class="article-title"></span><p class="article-line"></p>';
    row.querySelector(".article-title").textContent = host;
    var rows = document.querySelector(".article-rows");
    rows.insertBefore(row, rows.firstChild);
    return row;
  }

  function takeList(html) {
    var page = new DOMParser().parseFromString(html, "text/html");
    var list = page.querySelector(".article-list");
    if (!list) throw new Error("no list");
    document.querySelector(".article-list").replaceWith(list);
  }

  // save sends the link, and the page too when it was pasted.
  function save(form, address, html) {
    var button = form.querySelector("button");
    var failed = document.querySelector(".article-failed");
    if (failed) failed.hidden = true;
    var row = addRow(address);
    var body = new URLSearchParams({ url: address });
    if (html) body.set("html", html);
    button.disabled = true;
    fetch(form.action, { method: "POST", body: body })
      .then(function (r) { return r.text(); })
      .then(takeList)
      .catch(function () {
        row.remove(); button.disabled = false;
        if (failed) failed.hidden = false;
      });
  }

  document.addEventListener("submit", function (e) {
    var form = e.target;
    if (!form.matches(".article-add")) return;
    e.preventDefault();
    save(form, form.elements.url.value.trim());
  });

  // light takes off what a copied page drags along and nobody reads:
  // Safari writes every style into every tag.
  function light(html) {
    var page = new DOMParser().parseFromString(html, "text/html");
    page.querySelectorAll("style, script, svg, noscript")
      .forEach(function (el) { el.remove(); });
    page.querySelectorAll("[style]")
      .forEach(function (el) { el.removeAttribute("style"); });
    var heads = page.querySelectorAll("h1");
    if (heads.length === 1) cutAbove(page, heads[0]);
    return page.documentElement.outerHTML;
  }

  // What stands above the headline is the site's menu, as long as most
  // of the text comes after it.
  function cutAbove(page, head) {
    var above = page.createRange();
    above.setStart(page.body, 0);
    above.setEndBefore(head);
    var all = page.body.textContent.length;
    if (above.toString().length * 2 < all) above.deleteContents();
  }

  // Some sites let in browsers only. Then the reader copies the page
  // from there, and it is pasted anywhere here. A link that is pasted
  // is short, and goes in the field as always.
  document.addEventListener("paste", function (e) {
    var steps = document.querySelector(".article-paste");
    var html = e.clipboardData && e.clipboardData.getData("text/html");
    var text = html && e.clipboardData.getData("text/plain");
    if (!steps || !html || text.trim().split(/\s+/).length < 20) return;
    e.preventDefault();
    save(document.querySelector(".article-add"), steps.dataset.url,
      light(html));
  });
})();
