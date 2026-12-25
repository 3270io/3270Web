/* Session-screen management.
   -------------------------------------------------------------------------
   Two things make up the selection screen an operator meets: the preset
   host list (and who each entry is offered to), and the branding at the
   top. This page manages both, against /api/admin/profiles and
   /api/admin/menu-branding.

   The audience model is the server's: empty means everyone, and naming
   users, groups or roles narrows the preset to whoever matches at least
   one. This page only edits those lists; internal/users decides matching. */
(function () {
  'use strict';

  var rows = document.querySelector('[data-preset-rows]');
  if (!rows) return;

  var statusEl = document.querySelector('[data-ss-status]');
  var authEnabled = document.body.getAttribute('data-auth-enabled') === 'true';
  var dialogs = {};
  var lastFocus = null;
  var knownGroups = [];
  var knownUsers = [];
  // The bundled sample apps a preset may point at instead of a mainframe.
  var sampleApps = [];
  // The published set as last loaded, so the sample-app adder can tell which
  // of them are already on the list.
  var published = [];
  var editingName = null;

  document.querySelectorAll('[data-dialog]').forEach(function (el) {
    dialogs[el.getAttribute('data-dialog')] = el;
  });

  /* ---------------------------------------------------------------- utils */

  function setStatus(message, state) {
    if (!statusEl) return;
    statusEl.textContent = message || '';
    if (state) {
      statusEl.setAttribute('data-state', state);
    } else {
      statusEl.removeAttribute('data-state');
    }
    if (message) {
      try {
        statusEl.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
      } catch (_) {
        statusEl.scrollIntoView();
      }
    }
  }

  function api(method, url, body) {
    var options = {
      method: method,
      headers: { 'X-Requested-With': 'XMLHttpRequest' },
      credentials: 'same-origin'
    };
    if (body !== undefined) {
      options.headers['Content-Type'] = 'application/json';
      options.body = JSON.stringify(body);
    }
    return fetch(url, options).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (data) {
        if (!response.ok) {
          var failure = new Error(data.error || ('Request failed (' + response.status + ')'));
          // The body of a refusal is carried on the error rather than thrown
          // away. A library import answers a 400 with the report naming which
          // entry it could not store, and that is the half worth showing.
          failure.data = data;
          throw failure;
        }
        return data;
      });
    });
  }

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  /* Dialogs go on the shared modal stack (modal-utils.js), which owns the five
     things a dialog needs and that this file used to do only in part: focus
     moves in, Tab stays in, Escape closes the topmost one, the page behind the
     backdrop stops scrolling, and focus goes back where it came from.

     Focus was placed but never held. The preset form is a thousand pixels tall,
     so Tab ran off the end of it and into the page behind — thirteen presses in
     thirty left the dialog — and the removal confirmation, which has only two
     buttons, was left after the second. Both are aria-modal dialogs, so a
     screen reader had been told the page behind was not there. */

  function stack() {
    return window.ThreeSeventyWeb;
  }

  function openDialog(name) {
    var dialog = dialogs[name];
    if (!dialog) return;
    dialog.hidden = false;
    // A dialog re-opened after being scrolled through keeps its old scroll
    // offset, which opens it onto the middle of the form.
    dialog.scrollTop = 0;
    dialog.querySelectorAll('.admin-dialog-body').forEach(function (part) {
      part.scrollTop = 0;
    });
    // The first thing to fill in, not the first thing in the markup — the
    // close button leads the panel, and a confirmation's safe answer is its
    // first button, which is Cancel.
    var focusable = dialog.querySelector('input, select') ||
      dialog.querySelector('button:not(.admin-dialog-close)');
    if (stack() && typeof stack().pushModal === 'function') {
      stack().pushModal(dialog, function () { hideDialog(name); },
        { initialFocus: focusable || false });
      return;
    }
    // modal-utils.js absent (an older cached page, a stripped deployment):
    // place focus at least, which is what this file did before.
    lastFocus = document.activeElement;
    if (focusable) focusable.focus();
  }

  // hideDialog closes one dialog. Escape reaches it through the stack, which
  // has already popped the entry by the time this runs; popModal on a dialog
  // that is no longer on the stack is a no-op, so both routes end up here and
  // neither double-pops.
  function hideDialog(name) {
    var dialog = dialogs[name];
    if (!dialog || dialog.hidden) return;
    dialog.hidden = true;
    if (stack() && typeof stack().popModal === 'function') {
      stack().popModal(dialog);
      return;
    }
    if (lastFocus && lastFocus.focus) lastFocus.focus();
    lastFocus = null;
  }

  function closeDialogs() {
    Object.keys(dialogs).forEach(hideDialog);
  }

  // Escape is the shared stack's, which closes only the dialog on top. This
  // stands in when modal-utils.js is not there, because a dialog Escape does
  // not close is a dialog somebody is stuck in.
  document.addEventListener('keydown', function (event) {
    if (event.key !== 'Escape' || event.defaultPrevented) return;
    if (stack() && typeof stack().pushModal === 'function') return;
    closeDialogs();
  });
  document.querySelectorAll('[data-dialog-cancel]').forEach(function (button) {
    button.addEventListener('click', function () {
      var dialog = button.closest('[data-dialog]');
      if (dialog) {
        hideDialog(dialog.getAttribute('data-dialog'));
        return;
      }
      closeDialogs();
    });
  });
  Object.keys(dialogs).forEach(function (key) {
    dialogs[key].addEventListener('mousedown', function (event) {
      // Backdrop click closes; a click inside the panel must not.
      if (event.target === dialogs[key]) hideDialog(key);
    });
  });

  function confirmThen(title, description, action) {
    var dialog = dialogs.confirm;
    if (!dialog) { action(); return; }
    dialog.querySelector('[data-confirm-title]').textContent = title;
    dialog.querySelector('[data-confirm-desc]').textContent = description;
    var accept = dialog.querySelector('[data-confirm-accept]');
    var fresh = accept.cloneNode(true);
    accept.parentNode.replaceChild(fresh, accept);
    fresh.addEventListener('click', function () {
      closeDialogs();
      action();
    });
    openDialog('confirm');
  }

  /* -------------------------------------------------------------- presets */

  function splitList(value) {
    return (value || '').split(',').map(function (s) { return s.trim(); })
      .filter(function (s) { return s !== ''; });
  }

  // A preset is offered unless it says otherwise — and naming an audience
  // offers it to them whatever the flag says, which is what stops a preset
  // assigned to a group from the groups page reaching nobody. The server
  // agrees; see ConnectionProfile.offered.
  function isOffered(p) {
    if (!p.notOffered) return true;
    return !!((p.users || []).length || (p.groups || []).length || (p.roles || []).length);
  }

  function audienceCell(p) {
    var td = el('td');
    var users = p.users || [];
    var groups = p.groups || [];
    var roles = p.roles || [];
    if (!isOffered(p)) {
      // Said here rather than as a missing row: the preset exists, and the
      // difference between "nobody has it" and "it is not here" is the whole
      // point of the state.
      td.appendChild(el('span', 'admin-tag--unoffered', 'Not offered'));
      return td;
    }
    if (!users.length && !groups.length && !roles.length) {
      td.appendChild(el('span', 'admin-groups-none', 'Everyone'));
      return td;
    }
    var wrap = el('div', 'admin-groups');
    groups.forEach(function (name) {
      wrap.appendChild(el('span', 'admin-group-tag', name));
    });
    users.forEach(function (name) {
      wrap.appendChild(el('span', 'admin-group-tag admin-tag--user', name));
    });
    roles.forEach(function (name) {
      wrap.appendChild(el('span', 'admin-group-tag admin-tag--role',
        name === 'admin' ? 'administrators' : 'users'));
    });
    td.appendChild(wrap);
    return td;
  }

  function connectionFacts(p) {
    var facts = [];
    if (p.tls) facts.push(p.skipVerify ? 'TLS (unverified)' : 'TLS');
    if (p.luName) facts.push('LU ' + p.luName);
    if (p.model) facts.push(p.model);
    if (p.codePage) facts.push(p.codePage);
    return facts.join(' · ') || '—';
  }

  function renderRow(p) {
    var tr = el('tr');

    var nameCell = el('td');
    nameCell.appendChild(el('div', 'admin-username', p.name));
    if (p.description) nameCell.appendChild(el('div', 'admin-session-id', p.description));
    tr.appendChild(nameCell);

    // A bundled sample app has no address worth printing — the preset is
    // already named after the app, and "sampleapp:app1:3271" is how this
    // process addresses a listener it starts itself — so the column says what
    // the entry is instead. Same wording as the selection screen's own detail
    // column; see startSelectionScreen.
    var sample = sampleAppFor(p.host);
    tr.appendChild(el('td', 'sessions-host',
      sample
        ? 'Bundled sample app · port ' + (p.port || sample.port)
        : p.host + ':' + (p.port || 3270)));
    tr.appendChild(el('td', 'presets-conn', connectionFacts(p)));
    tr.appendChild(audienceCell(p));

    var actionsCell = el('td', 'admin-actions-cell');
    var actions = el('div', 'admin-actions');

    // The one control the seeded sample apps exist for: everything about them
    // is already decided, so putting them on the selection screen should not
    // mean opening a form to change nothing.
    if (!isOffered(p)) {
      var offer = el('button', 'primary', 'Offer');
      offer.type = 'button';
      offer.title = 'Offer this preset to everyone';
      // Every row has these three buttons, so each says which preset it is
      // for. "Offer" is a one-way action rather than a switch — it publishes
      // the preset to everyone and the button goes away — so it is named for
      // what it does and has no pressed state.
      offer.setAttribute('aria-label', 'Offer ' + p.name + ' to everyone');
      offer.addEventListener('click', function () {
        var payload = {};
        Object.keys(p).forEach(function (key) { payload[key] = p[key]; });
        payload.notOffered = false;
        api('POST', '/api/admin/profiles', payload)
          .then(function () {
            setStatus(p.name + ' is now offered to everyone. Edit it to narrow that.', 'ok');
            load();
          })
          .catch(function (error) { setStatus(error.message, 'error'); });
      });
      actions.appendChild(offer);
    }

    var edit = el('button', '', 'Edit');
    edit.type = 'button';
    edit.setAttribute('aria-label', 'Edit ' + p.name);
    edit.addEventListener('click', function () { openPreset(p); });
    actions.appendChild(edit);
    var remove = el('button', 'danger', 'Remove');
    remove.type = 'button';
    remove.setAttribute('aria-label', 'Remove ' + p.name);
    remove.addEventListener('click', function () {
      confirmThen('Remove ' + p.name + '?',
        'The preset disappears from the selection screen and the connect page for everybody it was offered to. Nobody’s open session is touched.',
        function () {
          api('POST', '/api/admin/profiles/delete', { name: p.name })
            .then(function () {
              setStatus(p.name + ' removed.', 'ok');
              load();
            })
            .catch(function (error) { setStatus(error.message, 'error'); });
        });
    });
    actions.appendChild(remove);
    actionsCell.appendChild(actions);
    tr.appendChild(actionsCell);
    return tr;
  }

  function render(profiles) {
    rows.textContent = '';
    if (!profiles.length) {
      var tr = el('tr');
      var td = el('td', 'admin-empty');
      td.colSpan = 5;
      td.appendChild(el('strong', '', 'No presets yet'));
      td.appendChild(document.createTextNode(sampleApps.length
        ? 'Add one to put a mainframe on the selection screen, or add a bundled sample app to have something to connect to without one.'
        : 'Add one to put a mainframe on the selection screen.'));
      tr.appendChild(td);
      rows.appendChild(tr);
      return;
    }
    profiles.forEach(function (p) { rows.appendChild(renderRow(p)); });
  }

  /* ---------------------------------------------------------- sample apps */

  // The bundled sample apps, offered as a list so a preset can name one
  // without anybody having to know the "sampleapp:<id>" form. Choosing one
  // fills the host and port in; typing over them afterwards is allowed, and
  // puts the select back to "a mainframe on the network".

  function fillSampleApps() {
    var field = document.querySelector('[data-preset-sample-field]');
    var select = document.querySelector('[data-preset-sample]');
    if (!field || !select) return;
    field.hidden = !sampleApps.length;

    while (select.options.length > 1) select.remove(1);
    sampleApps.forEach(function (app) {
      var option = document.createElement('option');
      option.value = app.host;
      option.textContent = app.name;
      option.setAttribute('data-port', app.port);
      select.appendChild(option);
    });
  }

  function sampleAppFor(hostValue) {
    var host = String(hostValue || '').trim().toLowerCase();
    for (var i = 0; i < sampleApps.length; i++) {
      if (String(sampleApps[i].host).toLowerCase() === host) return sampleApps[i];
    }
    return null;
  }

  // The same apps again, this time above the list rather than inside the
  // dialog: choosing one publishes it there and then.
  //
  // Nothing about a sample app preset is a decision — the host, the port and
  // the name are fixed, and TLS against a plaintext listener on loopback
  // cannot work — so putting it behind a form somebody has to fill in and
  // save is asking for agreement to values they were never offered a choice
  // about. An instance being evaluated or taught on has these and no
  // mainframe, and this is how its host list gets populated.

  function publishedSampleHost(hostValue) {
    var host = String(hostValue || '').trim().toLowerCase();
    for (var i = 0; i < published.length; i++) {
      if (String(published[i].host || '').trim().toLowerCase() === host) return published[i];
    }
    return null;
  }

  // A name nobody else is using. The store upserts by name, so a sample app
  // whose name collides with a mainframe preset would replace it silently.
  function freePresetName(preferred) {
    // No prototype, so a preset named "constructor" is a name and not a hit.
    var taken = Object.create(null);
    published.forEach(function (p) { taken[String(p.name || '').toLowerCase()] = true; });
    if (!taken[preferred.toLowerCase()]) return preferred;
    for (var n = 2; n < 100; n++) {
      var candidate = preferred + ' ' + n;
      // The server refuses a name past 64 characters, so the suffix has to
      // come out of the name rather than be added to it.
      if (candidate.length > 64) {
        candidate = preferred.slice(0, 64 - (' ' + n).length) + ' ' + n;
      }
      if (!taken[candidate.toLowerCase()]) return candidate;
    }
    return preferred;
  }

  var sampleAdd = document.querySelector('[data-preset-sample-add]');

  function fillSampleAppAdder() {
    if (!sampleAdd) return;

    while (sampleAdd.options.length > 1) sampleAdd.remove(1);
    var missing = 0;
    sampleApps.forEach(function (app) {
      var option = document.createElement('option');
      option.value = app.host;
      var already = !!publishedSampleHost(app.host);
      if (!already) missing++;
      // Said on the option rather than by hiding it: an app that is missing
      // from the list reads as one this instance does not have.
      option.textContent = already ? app.name + ' (already added)' : app.name;
      option.disabled = already;
      sampleAdd.appendChild(option);
    });
    sampleAdd.value = '';
    // The apps are seeded onto the list, so ordinarily every option here is
    // already on it and the control is a menu of things you cannot choose.
    // It comes back when one has been removed, which is the only state it
    // was ever any use in.
    sampleAdd.hidden = !missing;
  }

  if (sampleAdd) {
    sampleAdd.addEventListener('change', function () {
      var chosen = sampleAppFor(sampleAdd.value);
      sampleAdd.value = '';
      if (!chosen) return;
      var name = freePresetName(chosen.name);
      api('POST', '/api/admin/profiles', {
        name: name,
        host: chosen.host,
        port: chosen.port,
        // Offered to everybody, which is what the audience fields mean when
        // they are empty. Narrowing it is an edit away, and guessing an
        // audience nobody asked for would hide the preset from the person
        // who just added it.
        groups: [],
        users: [],
        roles: []
      })
        .then(function () {
          setStatus(name + ' added to the selection screen.', 'ok');
          return load();
        })
        .catch(function (error) { setStatus(error.message, 'error'); });
    });
  }

  var sampleSelect = document.querySelector('[data-preset-sample]');
  if (sampleSelect) {
    sampleSelect.addEventListener('change', function () {
      if (!presetForm) return;
      var chosen = sampleAppFor(sampleSelect.value);
      if (!chosen) return;
      presetForm.querySelector('#preset-host').value = chosen.host;
      presetForm.querySelector('#preset-port').value = chosen.port;
      // A sample app is a plaintext listener on loopback that this process
      // started. TLS against it cannot succeed, so leaving a tick behind from
      // a previous edit would only produce a preset that fails to connect.
      presetForm.querySelector('[data-preset-tls]').checked = false;
      presetForm.querySelector('[data-preset-skipverify]').checked = false;
      if (!presetForm.querySelector('#preset-name').value.trim()) {
        presetForm.querySelector('#preset-name').value = chosen.name;
      }
    });
  }

  var hostInput = document.querySelector('#preset-host');
  if (hostInput && sampleSelect) {
    hostInput.addEventListener('input', function () {
      var chosen = sampleAppFor(hostInput.value);
      sampleSelect.value = chosen ? chosen.host : '';
    });
  }

  function fillDatalist(selector, names) {
    var list = document.querySelector(selector);
    if (!list) return;
    list.textContent = '';
    (names || []).forEach(function (name) {
      var option = document.createElement('option');
      option.value = name;
      list.appendChild(option);
    });
  }

  function load() {
    return api('GET', '/api/admin/profiles')
      .then(function (data) {
        knownGroups = data.groups || [];
        knownUsers = data.usernames || [];
        sampleApps = data.sampleApps || [];
        published = data.profiles || [];
        fillDatalist('[data-preset-known-groups]', knownGroups);
        fillDatalist('[data-preset-known-users]', knownUsers);
        fillSampleApps();
        fillSampleAppAdder();
        // With nobody to narrow an audience to, the fieldset would only
        // mislead: everything published is for the one operator.
        var audience = document.querySelector('[data-preset-audience]');
        if (audience) audience.hidden = !authEnabled;
        render(data.profiles || []);
      })
      .catch(function (error) {
        rows.textContent = '';
        var tr = el('tr');
        var td = el('td', 'admin-empty');
        td.colSpan = 5;
        td.appendChild(el('strong', '', 'Could not load presets'));
        td.appendChild(document.createTextNode(error.message));
        tr.appendChild(td);
        rows.appendChild(tr);
      });
  }

  var presetForm = document.querySelector('[data-preset-form]');

  function openPreset(p) {
    editingName = p ? p.name : null;
    var dialog = dialogs.preset;
    if (!dialog || !presetForm) return;
    dialog.querySelector('[data-preset-dialog-title]').textContent =
      p ? 'Edit ' + p.name : 'Add preset';
    presetForm.reset();
    // A new preset is offered — somebody filling this form in is adding a
    // host for people to use. Only the seeded sample apps start out withheld.
    presetForm.querySelector('[data-preset-offered]').checked = p ? isOffered(p) : true;
    if (p) {
      presetForm.querySelector('#preset-name').value = p.name || '';
      presetForm.querySelector('#preset-description').value = p.description || '';
      presetForm.querySelector('#preset-host').value = p.host || '';
      presetForm.querySelector('#preset-port').value = p.port || '';
      presetForm.querySelector('#preset-lu').value = p.luName || '';
      presetForm.querySelector('#preset-model').value = p.model || '';
      presetForm.querySelector('#preset-codepage').value = p.codePage || '';
      presetForm.querySelector('[data-preset-tls]').checked = !!p.tls;
      presetForm.querySelector('[data-preset-skipverify]').checked = !!p.skipVerify;
      presetForm.querySelector('#preset-groups').value = (p.groups || []).join(', ');
      presetForm.querySelector('#preset-users').value = (p.users || []).join(', ');
      presetForm.querySelectorAll('[data-preset-role]').forEach(function (box) {
        box.checked = (p.roles || []).indexOf(box.value) !== -1;
      });
    }
    // After the fields, so the select agrees with the host actually loaded.
    if (sampleSelect) {
      var sample = p ? sampleAppFor(p.host) : null;
      sampleSelect.value = sample ? sample.host : '';
    }
    openDialog('preset');
  }

  var addButton = document.querySelector('[data-preset-add]');
  if (addButton) {
    addButton.addEventListener('click', function () { openPreset(null); });
  }

  if (presetForm) {
    presetForm.addEventListener('submit', function (event) {
      event.preventDefault();
      var roles = [];
      presetForm.querySelectorAll('[data-preset-role]').forEach(function (box) {
        if (box.checked) roles.push(box.value);
      });
      var payload = {
        name: presetForm.querySelector('#preset-name').value.trim(),
        description: presetForm.querySelector('#preset-description').value.trim(),
        host: presetForm.querySelector('#preset-host').value.trim(),
        port: parseInt(presetForm.querySelector('#preset-port').value, 10) || 0,
        luName: presetForm.querySelector('#preset-lu').value.trim(),
        model: presetForm.querySelector('#preset-model').value.trim(),
        codePage: presetForm.querySelector('#preset-codepage').value.trim(),
        tls: presetForm.querySelector('[data-preset-tls]').checked,
        skipVerify: presetForm.querySelector('[data-preset-skipverify]').checked,
        groups: splitList(presetForm.querySelector('#preset-groups').value),
        users: splitList(presetForm.querySelector('#preset-users').value),
        roles: roles,
        // Sent rather than left out: the store replaces the whole preset by
        // name, so a field this form does not carry is a field the save
        // clears — a withheld preset would quietly go out to everybody on the
        // first edit of its description.
        notOffered: !presetForm.querySelector('[data-preset-offered]').checked
      };

      // Renaming during an edit would otherwise leave the old entry behind:
      // the store upserts by name, so the rename is a save plus a delete. The
      // store matches names case-insensitively (and trimmed), so a case-only
      // rename replaces the entry in place — deleting the "old" name would then
      // delete the entry that was just saved. Compare the same way the store
      // does and only delete a genuinely different name.
      var presetNameKey = function (value) { return (value || '').trim().toLowerCase(); };
      var oldName = editingName && presetNameKey(editingName) !== presetNameKey(payload.name)
        ? editingName
        : null;

      api('POST', '/api/admin/profiles', payload)
        .then(function () {
          if (oldName) {
            return api('POST', '/api/admin/profiles/delete', { name: oldName });
          }
        })
        .then(function () {
          closeDialogs();
          setStatus(payload.name + ' saved.', 'ok');
          load();
        })
        .catch(function (error) { setStatus(error.message, 'error'); });
    });
  }

  /* ------------------------------------------------------------- branding */

  function loadBranding() {
    return api('GET', '/api/admin/menu-branding').then(function (data) {
      var brand = data.branding || {};
      document.querySelector('#branding-title-input').value = brand.Title || brand.title || '';
      document.querySelector('#branding-banner').value = (brand.Banner || brand.banner || []).join('\n');
      document.querySelector('#branding-footer').value = brand.Footer || brand.footer || '';
      var limits = data.limits || {};
      document.querySelector('[data-branding-limits]').textContent =
        'Up to ' + limits.bannerLines + ' lines of ' + limits.lineWidth +
        ' characters. ' + limits.charset + '.';
      return refreshPreview();
    });
  }

  function refreshPreview() {
    return api('GET', '/api/admin/menu-preview').then(function (data) {
      document.querySelector('[data-branding-preview]').textContent =
        (data.rows || []).join('\n');
    });
  }

  var brandingForm = document.querySelector('[data-branding-form]');
  if (brandingForm) {
    brandingForm.addEventListener('submit', function (event) {
      event.preventDefault();
      api('POST', '/api/admin/menu-branding', {
        Title: document.querySelector('#branding-title-input').value,
        Banner: document.querySelector('#branding-banner').value.split('\n'),
        Footer: document.querySelector('#branding-footer').value
      }).then(function (data) {
        // What the server changed is shown rather than swallowed: silently
        // dropping a character somebody drew artwork with is how a banner
        // ends up wrong on a screen the person editing it never sees.
        var notes = brandingForm.querySelector('[data-branding-notes]');
        if ((data.notes || []).length) {
          notes.querySelector('span').textContent = data.notes.join('. ') + '.';
          notes.hidden = false;
        } else {
          notes.hidden = true;
        }
        setStatus('Branding saved.', 'ok');
        return refreshPreview();
      }).catch(function (error) { setStatus(error.message, 'error'); });
    });
  }

  var brandingReset = document.querySelector('[data-branding-reset]');
  if (brandingReset) {
    brandingReset.addEventListener('click', function () {
      api('POST', '/api/admin/menu-branding', { reset: true })
        .then(function () {
          setStatus('Branding restored to the default.', 'ok');
          return loadBranding();
        })
        .catch(function (error) { setStatus(error.message, 'error'); });
    });
  }

  /* -------------------------------------------------------------- library */

  /* The presets and the recorded tasks as one document, so a second
     deployment is set up by importing rather than by retyping. The server
     does the deciding; this is a file picker, a report and two buttons.

     Choosing a file runs the import as a dry run, which is the only reason
     the flow has two steps: the report of what would change is worth reading
     before anything changes, and an administrator pointing a file at a
     production host list should not find out what was in it afterwards. */
  var libraryFile = document.querySelector('[data-library-file]');
  var libraryReportEl = document.querySelector('[data-library-report]');
  var libraryRows = document.querySelector('[data-library-rows]');
  var libraryNotes = document.querySelector('[data-library-notes]');
  var libraryActions = document.querySelector('[data-library-actions]');
  var libraryApply = document.querySelector('[data-library-apply]');
  var libraryReplace = document.querySelector('[data-library-replace]');
  // The parsed document, held between the dry run and the import so the file
  // is read once and the two passes cannot disagree about what was in it.
  var libraryDoc = null;

  var libraryDownload = document.querySelector('[data-library-download]');
  if (libraryDownload) {
    libraryDownload.addEventListener('click', function () {
      var include = document.querySelector('[data-library-include]').value;
      var url = '/api/library?download=1';
      if (include) url += '&include=' + encodeURIComponent(include);
      // A navigation rather than a fetch: the response carries
      // Content-Disposition, and letting the browser handle it is what puts
      // the file in the downloads folder instead of in memory.
      window.location.href = url;
    });
  }

  function clearLibraryReport() {
    libraryDoc = null;
    if (libraryRows) libraryRows.textContent = '';
    if (libraryReportEl) libraryReportEl.hidden = true;
    if (libraryNotes) libraryNotes.hidden = true;
    if (libraryActions) libraryActions.hidden = true;
  }

  /* problem is the refusal that came with the report, when there was one. It
     is repeated beside the table as well as in the status line at the top of
     the page: the report is what somebody is reading when a file is refused,
     and a table of results with the reason it did not happen three screens
     away reads as a record of things that did. */
  function renderLibraryReport(report, problem) {
    if (!libraryRows) return;
    libraryRows.textContent = '';
    (report.entries || []).forEach(function (entry) {
      var tr = el('tr');
      tr.appendChild(el('td', '', entry.name || ''));
      tr.appendChild(el('td', '', entry.kind === 'task' ? 'Task' : 'Host preset'));
      var action = el('td');
      action.appendChild(el('strong', '', entry.action || ''));
      tr.appendChild(action);
      tr.appendChild(el('td', 'subtle', entry.reason || ''));
      libraryRows.appendChild(tr);
    });
    libraryReportEl.hidden = (report.entries || []).length === 0;

    var caption = document.querySelector('[data-library-caption]');
    if (caption) {
      if (problem) {
        // A refused import reports dryRun:false — it was a real attempt — but
        // nothing was written, and a caption saying what the file "did" would
        // be the one line on the page that is untrue.
        caption.textContent = 'What this file would have done. It was refused, so nothing was written.';
      } else if (report.dryRun) {
        caption.textContent = 'What importing this file would do. Nothing has been written.';
      } else {
        caption.textContent = 'What importing this file did.';
      }
    }

    var notes = (report.notes || []).slice();
    // Given a full stop if it has none: the notes are joined into one
    // paragraph, and a refusal running straight into the next sentence reads
    // as one long claim about the host list.
    if (problem) notes.unshift(/[.!?]$/.test(problem) ? problem : problem + '.');
    if (notes.length && libraryNotes) {
      libraryNotes.querySelector('span').textContent = notes.join(' ');
      libraryNotes.hidden = false;
    } else if (libraryNotes) {
      libraryNotes.hidden = true;
    }
  }

  function libraryTally(report) {
    return 'Adds ' + (report.added || 0) +
      ', replaces ' + (report.replaced || 0) +
      ', skips ' + (report.skipped || 0) + '.';
  }

  function libraryImportURL(dryRun) {
    var url = '/api/library?';
    if (dryRun) url += 'dryRun=true&';
    return url + 'onConflict=' + (libraryReplace && libraryReplace.checked ? 'replace' : 'skip');
  }

  function dryRunLibrary() {
    if (!libraryDoc) return;
    api('POST', libraryImportURL(true), libraryDoc)
      .then(function (data) {
        var report = data.report || {};
        renderLibraryReport(report);
        libraryActions.hidden = false;
        setStatus('Nothing has changed yet. ' + libraryTally(report), 'ok');
      })
      .catch(function (error) {
        // A refusal carries the same report, and it is the useful half of the
        // answer: it names the entry this instance cannot store.
        if (error.data && error.data.report) renderLibraryReport(error.data.report, error.message);
        libraryActions.hidden = true;
        setStatus(error.message, 'error');
      });
  }

  if (libraryFile) {
    libraryFile.addEventListener('change', function () {
      clearLibraryReport();
      var file = libraryFile.files && libraryFile.files[0];
      if (!file) return;
      var reader = new FileReader();
      reader.onload = function () {
        try {
          libraryDoc = JSON.parse(reader.result);
        } catch (_) {
          setStatus('That file is not a 3270Web library.', 'error');
          return;
        }
        dryRunLibrary();
      };
      reader.onerror = function () { setStatus('That file could not be read.', 'error'); };
      reader.readAsText(file);
    });
  }

  // Changing the conflict answer re-asks the question rather than leaving a
  // report on screen that describes the other policy.
  if (libraryReplace) {
    libraryReplace.addEventListener('change', dryRunLibrary);
  }

  if (libraryApply) {
    libraryApply.addEventListener('click', function () {
      if (!libraryDoc) return;
      api('POST', libraryImportURL(false), libraryDoc)
        .then(function (data) {
          var report = data.report || {};
          renderLibraryReport(report);
          libraryActions.hidden = true;
          libraryFile.value = '';
          libraryDoc = null;
          setStatus('Library imported. ' + libraryTally(report), 'ok');
          return load();
        })
        .catch(function (error) {
          if (error.data && error.data.report) renderLibraryReport(error.data.report, error.message);
          setStatus(error.message, 'error');
        });
    });
  }

  load();
  loadBranding().catch(function (error) { setStatus(error.message, 'error'); });
})();
