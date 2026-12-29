$.MyAPP = {};

// The API rejects changes without the token of this session
$.ajaxSetup({ headers: { 'X-Xsrftoken': $('meta[name="xsrf-token"]').attr('content') } });

$.MyAPP.Disconnect = function (cname){
  console.log(cname)
  $.ajax({
    type: "DELETE",
    dataType: "json",
    url: "/api/v1/session",
    data: JSON.stringify({ "cname": cname }),
    success: function(data) {
      location.reload();
      console.log(data);
    },
    error: function(a,b,c) {
      console.log(a,b,c)
      location.reload();
    }
  });
}

$.MyAPP.Restart = function (sname){
  console.log(sname)
  $.ajax({
    type: "POST",
    dataType: "json",
    contentType: "application/json",
    url: "/api/v1/signal",
    data: JSON.stringify({ "sname": sname }),
    success: function(data) {
      location.reload();
      console.log(data);
    },
    error: function(a,b,c) {
      console.log(a,b,c)
      location.reload();
    }
  });
}

// Language switch, read by the server on the next request
$('.lang-btn').on('click', function () {
  document.cookie = 'lang=' + $(this).data('lang') + '; path=/; max-age=31536000; SameSite=Lax';
  location.reload();
});

// Tell screen readers whether the content of a card is visible
$('.card').on('collapsed.lte.cardwidget expanded.lte.cardwidget', function (event) {
  $(this).find('[data-card-widget="collapse"]').attr('aria-expanded', event.type === 'expanded');
});

// Copy modal content to clipboard
$('.copy-modal-data-btn').on('click', function () {
var $modal = $(this).closest('.modal');
var content = '';
$modal.find('.copy-details').each(function () {
content += $(this).text().replace(/:\s/g, ': ') + '\n';
});
content = content.replace(/:\s\n/g, ': ');
var $tempTextArea = $('<textarea>').val(content).css('position', 'absolute').css('left', '-9999px');
$('body').append($tempTextArea);
$tempTextArea.select();
document.execCommand('copy');
$tempTextArea.remove();
});


// Copy the text of a button and tell so, also to screen readers
if (window.ClipboardJS && document.querySelector('.button-copy')) {
  $('.button-copy').after('<span class="ml-2" role="status"></span>');
  new ClipboardJS('.button-copy').on('success', function (event) {
    $(event.trigger).next().text(event.trigger.dataset.copied);
    event.clearSelection();
  });
}

// Replaces a <textarea data-editor-height="..."> by an editor that follows the theme of the page.
function createEditor(textarea) {
  var editor = ace.edit();
  editor.container.style.height = textarea.dataset.editorHeight;
  editor.setOptions({
    mode: "ace/mode/ovpn",
    readOnly: textarea.readOnly,
    showPrintMargin: false,
    wrap: true,
    enableKeyboardAccessibility: true // Tab moves on, otherwise the editor would catch the keyboard
  });
  editor.renderer.scroller.setAttribute("aria-label", textarea.getAttribute("aria-label"));
  editor.renderer.$gutter.setAttribute("tabindex", -1); // the line numbers offer nothing to operate
  editor.renderer.$gutter.setAttribute("aria-hidden", true);

  function applyTheme() {
    editor.setTheme("ace/theme/" + (document.body.classList.contains("dark-mode") ? "clouds_midnight" : "clouds"));
  }
  applyTheme();
  new MutationObserver(applyTheme).observe(document.body, { attributeFilter: ["class"] });

  editor.session.setValue(textarea.value);
  textarea.parentNode.insertBefore(editor.container, textarea);
  textarea.style.display = "none";
  textarea.form.addEventListener("submit", function() {
    textarea.value = editor.getValue();
  }, true);
}
document.querySelectorAll("textarea[data-editor-height]").forEach(createEditor);

// Typing another address also chooses it in the list, and choosing from the list clears it
$('#otherip').on('input', function () { if (this.value) { $('#staticip').val('other'); } });
$('#staticip').on('change', function () { if (this.value !== 'other') { $('#otherip').val(''); } });
