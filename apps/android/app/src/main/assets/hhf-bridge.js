// Defines HHFAndroid, the app's side of the tracker's page.
//
// The app runs this before any of the page's own scripts, on the tracker's
// origin only. HHFAndroidPort is a message port the web view puts in the
// page for that same origin; everything below is a thin wrapper that turns a
// method call into one JSON message on it (see core/Bridge.kt for the
// messages, and PageBridge.kt for the other end).
//
//   HHFAndroid.saveFile(filename, mimeType, base64)   save into Downloads
//   HHFAndroid.openFile(filename, mimeType, base64)   show in another app
//   HHFAndroid.appVersion()                           the app's version
//   HHFAndroid.openSettings()                         the app's settings
//
// saveFile and openFile return nothing: the app tells the person what
// happened itself, with a message on screen.
(function () {
  'use strict';
  if (window.HHFAndroid || typeof HHFAndroidPort === 'undefined') return;
  var port = HHFAndroidPort;

  function send(message) {
    port.postMessage(JSON.stringify(message));
  }

  function file(type, filename, mimeType, base64) {
    send({
      t: type,
      name: String(filename == null ? '' : filename),
      mime: String(mimeType == null ? '' : mimeType),
      data: String(base64 == null ? '' : base64)
    });
  }

  var api = {
    saveFile: function (filename, mimeType, base64) { file('save', filename, mimeType, base64); },
    openFile: function (filename, mimeType, base64) { file('open', filename, mimeType, base64); },
    appVersion: function () { return "__HHF_APP_VERSION__"; },
    openSettings: function () { send({ t: 'settings' }); }
  };

  // Not writable: a script that ends up in the page cannot swap the object
  // for its own and catch a backup on its way out.
  Object.defineProperty(window, 'HHFAndroid', { value: Object.freeze(api), enumerable: true });
})();
