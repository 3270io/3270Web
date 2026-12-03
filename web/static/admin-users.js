/* Account administration.
   -------------------------------------------------------------------------
   Renders the account table and drives the add / reset / role / enable /
   delete actions against /api/admin/users.

   The server is the authority on every rule here — last-admin protection,
   self-lockout, password length. This mirrors those rules only to grey out
   controls that would fail, and always shows the server's message when one
   does, rather than inventing its own. */
(function () {
  'use strict';

  var rows = document.querySelector('[data-admin-rows]');
  if (!rows) return;

  var statusEl = document.querySelector('[data-admin-status]');
  var countEl = document.querySelector('[data-admin-count]');
  var filterEl = document.querySelector('[data-admin-filter]');
  var onlyEl = document.querySelector('[data-admin-only]');
  var dialogs = {};
  var lastFocus = null;
  var cache = [];
  // Every group in use and where groups come from, both from the listing, so
  // the dialog can offer names and explain when it will not accept a change.
  var knownGroups = [];
  var groupsFromProvider = false;
  // The role each group grants its members, keyed by group name.
  var groupRoles = {};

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
    // The status line sits above the table, at the top of a page that on a
    // phone is several screens long. Saying "account created" where nobody is
    // looking is the same as not saying it: after adding an account the
    // administrator is left staring at an unchanged form area wondering
    // whether it worked. Bring the answer to them.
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
          // Prefer the server's wording; it knows why it refused.
          throw new Error(data.error || ('Request failed (' + response.status + ')'));
        }
        return data;
      });
    });
  }

  /* --------------------------------------------------------------- dialogs */

  /* Dialogs go on the shared modal stack (modal-utils.js), which owns the five
     things a dialog needs and that this file used to arrange for itself: focus
     moves in, Tab stays in, Escape closes the topmost one, the page behind the
     backdrop stops scrolling, and focus goes back where it came from.

     Doing it by hand got three of the five wrong. Focus was placed but never
     held, so Tab walked straight out of an aria-modal dialog and onto the table
     behind it — on a phone that means the next tap lands on Delete for some
     other account. Escape closed every dialog at once rather than the one on
     top. And nothing locked the background, so a flick past the end of a long
     member list scrolled the page underneath instead. */

  function stack() {
    return window.ThreeSeventyWeb;
  }

  function openDialog(name) {
    var dialog = dialogs[name];
    if (!dialog) return;
    dialog.hidden = false;
    // A dialog re-opened after being scrolled through keeps its old scroll
    // offset, which on a phone means opening onto the middle of the form.
    dialog.scrollTop = 0;
    dialog.querySelectorAll('.admin-dialog-body').forEach(function (part) {
      part.scrollTop = 0;
    });
    // The first thing to fill in, not the first thing in the markup — the
    // close button leads the panel, and opening a dialog with focus on its
    // dismiss control reads as "are you sure you meant to do that".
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
  // stands in when modal-utils.js is not there — an older cached page, a
  // stripped deployment — because a dialog Escape does not close is a dialog
  // somebody is stuck in.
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

  /* --------------------------------------------------------------- render */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function pill(className, text) {
    return el('span', 'pill ' + className, text);
  }

  // name is what a screen reader announces. Every row carries the same five
  // buttons, so "Delete" on its own is a list of identical controls; the name
  // says whose. It starts with the visible text, which is what somebody
  // operating the page by voice says to press it.
  function actionButton(label, className, handler, name) {
    var button = el('button', className || '', label);
    button.type = 'button';
    if (name) button.setAttribute('aria-label', name);
    button.addEventListener('click', handler);
    return button;
  }

  function renderRow(user) {
    var tr = el('tr');
    tr.setAttribute('data-disabled', String(user.disabled));

    var accountCell = el('td');
    var wrap = el('div', 'admin-user');
    wrap.appendChild(el('span', 'admin-avatar', (user.username || '?').charAt(0)));
    var nameWrap = el('div');
    nameWrap.appendChild(el('div', 'admin-username', user.username));
    if (user.self) nameWrap.appendChild(el('span', 'admin-self-tag', 'you'));
    // Where the account comes from, when it is not from here. It explains the
    // absent password controls below, and it is what tells an administrator
    // that renaming this person happens in the directory rather than here.
    if (user.external) {
      var origin = el('span', 'admin-origin-tag', 'single sign-on');
      if (user.issuer) origin.title = 'Signs in through ' + user.issuer;
      nameWrap.appendChild(origin);
    }
    wrap.appendChild(nameWrap);
    accountCell.appendChild(wrap);
    tr.appendChild(accountCell);

    var roleCell = el('td');
    if (user.effectiveRole === 'admin' && user.role !== 'admin') {
      // An inherited role, and where it came from — "why is this person an
      // administrator" must be answerable by reading the row.
      roleCell.appendChild(pill('pill--admin', 'Administrator'));
      var via = el('div', 'admin-role-via', 'via ' + (user.roleGroups || []).join(', '));
      roleCell.appendChild(via);
    } else {
      roleCell.appendChild(user.role === 'admin'
        ? pill('pill--admin', 'Administrator')
        : pill('pill--user', 'User'));
    }
    tr.appendChild(roleCell);

    // The teams this account is in, which is what decides the mainframes it is
    // offered. Shown as its own column rather than buried in a dialog: an
    // administrator looking for "who can reach production" is reading down it.
    var groupsCell = el('td');
    if ((user.groups || []).length === 0) {
      groupsCell.appendChild(el('span', 'admin-groups-none', '—'));
    } else {
      var wrapGroups = el('div', 'admin-groups');
      user.groups.forEach(function (name) {
        wrapGroups.appendChild(el('span', 'admin-group-tag', name));
      });
      groupsCell.appendChild(wrapGroups);
    }
    tr.appendChild(groupsCell);

    var statusCell = el('td');
    if (user.disabled) {
      statusCell.appendChild(pill('pill--off', 'Disabled'));
    } else if (user.mustChangePassword) {
      statusCell.appendChild(pill('pill--warn', 'Must change password'));
    } else {
      statusCell.appendChild(pill('pill--ok', 'Active'));
    }
    tr.appendChild(statusCell);

    tr.appendChild(el('td', '', user.createdAt));

    var actionsCell = el('td', 'admin-actions-cell');
    var actions = el('div', 'admin-actions');

    // An account that signs in through the identity provider has no local
    // password, and the server refuses to give it one — a second door the
    // provider knows nothing about is one it cannot close. So the control is
    // absent rather than present and failing.
    if (!user.external) {
      actions.appendChild(actionButton('Reset password', '', function () {
        openReset(user);
      }, 'Reset password for ' + user.username));
    }

    actions.appendChild(actionButton('Groups', '', function () {
      openGroups(user);
    }, 'Groups for ' + user.username));

    // Each of these would lock the administrator out of the page they are
    // standing on, so the server refuses them and the UI does not offer them.
    if (!user.self) {
      actions.appendChild(actionButton(
        user.role === 'admin' ? 'Make user' : 'Make admin', '',
        function () {
          confirmThen(
            user.role === 'admin' ? 'Remove administrator role?' : 'Grant administrator role?',
            user.role === 'admin'
              ? user.username + ' will keep their own sessions but lose account management.'
              : user.username + ' will be able to manage accounts and instance settings.',
            function () {
              update(user, { role: user.role === 'admin' ? 'user' : 'admin' },
                'Role updated for ' + user.username + '.');
            });
        },
        (user.role === 'admin' ? 'Make user: ' : 'Make admin: ') + user.username));

      actions.appendChild(actionButton(
        user.disabled ? 'Enable' : 'Disable', '',
        function () {
          if (!user.disabled) {
            confirmThen('Disable ' + user.username + '?',
              'They will be signed out immediately and will not be able to sign in again until re-enabled.',
              function () {
                update(user, { disabled: true }, user.username + ' disabled.');
              });
          } else {
            update(user, { disabled: false }, user.username + ' enabled.');
          }
        },
        (user.disabled ? 'Enable ' : 'Disable ') + user.username));

      actions.appendChild(actionButton('Delete', 'danger', function () {
        confirmThen('Delete ' + user.username + '?',
          'The account is removed permanently and they are signed out. This cannot be undone.',
          function () {
            api('DELETE', '/api/admin/users/' + encodeURIComponent(user.id))
              .then(function () {
                setStatus(user.username + ' deleted.', 'ok');
                load();
              })
              .catch(function (error) { setStatus(error.message, 'error'); });
          });
      }, 'Delete ' + user.username));
    }

    actionsCell.appendChild(actions);
    tr.appendChild(actionsCell);
    return tr;
  }

  /* The filter runs here, like the audit page's: the list is at most a few
     hundred accounts, so a round trip per keystroke buys nothing. */
  function matches(user) {
    var only = onlyEl ? onlyEl.value : '';
    switch (only) {
      // Filtered on the effective role: somebody looking for "the
      // administrators" is asking who holds the power, not how they came by it.
      case 'admin':
        if (user.effectiveRole !== 'admin') return false;
        break;
      case 'user':
        if (user.effectiveRole === 'admin') return false;
        break;
      case 'disabled':
        if (!user.disabled) return false;
        break;
      case 'must-change':
        if (!user.mustChangePassword) return false;
        break;
      case 'external':
        if (!user.external) return false;
        break;
    }

    var needle = (filterEl ? filterEl.value : '').trim().toLowerCase();
    if (!needle) return true;
    var haystack = [user.username, user.role, (user.groups || []).join(' ')]
      .join(' ').toLowerCase();
    return haystack.indexOf(needle) !== -1;
  }

  function render(users) {
    cache = users;
    rows.textContent = '';

    var visible = users.filter(matches);

    if (!visible.length) {
      var tr = el('tr');
      var td = el('td', 'admin-empty');
      td.colSpan = 6;
      if (users.length) {
        td.appendChild(el('strong', '', 'Nothing matches that filter'));
        td.appendChild(document.createTextNode('Clear the search or show everyone.'));
      } else {
        td.appendChild(el('strong', '', 'No accounts yet'));
        td.appendChild(document.createTextNode('Add one to let somebody sign in.'));
      }
      tr.appendChild(td);
      rows.appendChild(tr);
    } else {
      visible.forEach(function (user) { rows.appendChild(renderRow(user)); });
    }

    if (countEl) {
      // Effective administrators, so the count agrees with the pills below it
      // when a group is what grants the role.
      var admins = users.filter(function (u) { return u.effectiveRole === 'admin'; }).length;
      var total = users.length + (users.length === 1 ? ' account' : ' accounts') +
        ' · ' + admins + (admins === 1 ? ' administrator' : ' administrators');
      countEl.textContent = visible.length === users.length
        ? total
        : visible.length + ' of ' + total;
    }
  }

  /* --------------------------------------------------------------- actions */

  function load() {
    return api('GET', '/api/admin/users')
      .then(function (data) {
        knownGroups = data.groups || [];
        groupsFromProvider = !!data.groupsFromProvider;
        groupRoles = data.groupRoles || {};
        render(data.users || []);
      })
      .catch(function (error) {
        rows.textContent = '';
        var tr = el('tr');
        var td = el('td', 'admin-empty');
        td.colSpan = 6;
        td.appendChild(el('strong', '', 'Could not load accounts'));
        td.appendChild(document.createTextNode(error.message));
        tr.appendChild(td);
        rows.appendChild(tr);
        if (countEl) countEl.textContent = '';
      });
  }

  function update(user, patch, successMessage) {
    return api('PATCH', '/api/admin/users/' + encodeURIComponent(user.id), patch)
      .then(function () {
        setStatus(successMessage, 'ok');
        return load();
      })
      .catch(function (error) { setStatus(error.message, 'error'); });
  }

  function confirmThen(title, description, action) {
    var dialog = dialogs.confirm;
    if (!dialog) { action(); return; }

    dialog.querySelector('[data-confirm-title]').textContent = title;
    dialog.querySelector('[data-confirm-desc]').textContent = description;

    var accept = dialog.querySelector('[data-confirm-accept]');
    // Replacing the node drops every listener from a previous confirmation,
    // so an old action cannot fire on this one.
    var fresh = accept.cloneNode(true);
    accept.parentNode.replaceChild(fresh, accept);
    fresh.addEventListener('click', function () {
      closeDialogs();
      action();
    });

    openDialog('confirm');
  }

  var resetTarget = null;

  function openReset(user) {
    resetTarget = user;
    var dialog = dialogs.reset;
    if (!dialog) return;
    dialog.querySelector('[data-reset-name]').textContent = user.username;
    var form = dialog.querySelector('[data-reset-form]');
    form.reset();
    var meter = form.querySelector('[data-pw-meter]');
    if (meter) meter.setAttribute('data-score', '0');
    openDialog('reset');
  }

  /* ---------------------------------------------------------------- groups */

  var groupsTarget = null;

  function openGroups(user) {
    groupsTarget = user;
    var dialog = dialogs.groups;
    if (!dialog) return;
    dialog.querySelector('[data-groups-name]').textContent = user.username;

    var input = dialog.querySelector('#groups-input');
    input.value = (user.groups || []).join(', ');

    // An account the directory owns cannot have its groups edited here: the
    // next sign-in would overwrite whatever was typed, so the control says so
    // instead of accepting a change that will not last.
    var fromProvider = user.external && groupsFromProvider;
    dialog.querySelector('[data-groups-provider]').hidden = !fromProvider;
    input.readOnly = fromProvider;
    dialog.querySelector('[data-groups-save]').disabled = fromProvider;

    // Offer the names already in use, so the same team is not spelled two ways.
    var list = dialog.querySelector('[data-known-groups]');
    list.textContent = '';
    knownGroups.forEach(function (name) {
      var option = document.createElement('option');
      option.value = name;
      list.appendChild(option);
    });

    openDialog('groups');
  }

  var groupsForm = document.querySelector('[data-groups-form]');
  if (groupsForm) {
    groupsForm.addEventListener('submit', function (event) {
      event.preventDefault();
      if (!groupsTarget) return;
      var raw = groupsForm.querySelector('#groups-input').value;
      var groups = raw.split(',').map(function (s) { return s.trim(); })
        .filter(function (s) { return s !== ''; });

      api('PATCH', '/api/admin/users/' + encodeURIComponent(groupsTarget.id), { groups: groups })
        .then(function () {
          setStatus('Groups updated for ' + groupsTarget.username + '.', 'ok');
          closeDialogs();
          load();
        })
        .catch(function (error) { setStatus(error.message, 'error'); });
    });
  }

  /* ----------------------------------------------------------- group roles */

  // A role a group grants its members. The list is the groups in use; each
  // row's select talks to the server as soon as it changes, because the
  // grant takes effect immediately — a "save" button would only postpone
  // telling the administrator what they just did.

  function renderGroupRoles() {
    var list = document.querySelector('[data-group-roles-list]');
    var empty = document.querySelector('[data-group-roles-empty]');
    if (!list) return;
    list.textContent = '';
    if (empty) empty.hidden = knownGroups.length > 0;

    knownGroups.forEach(function (name) {
      var row = el('div', 'group-role-row');
      row.appendChild(el('span', 'admin-group-tag', name));

      var select = document.createElement('select');
      select.setAttribute('aria-label', 'Role granted by ' + name);
      [['user', 'No extra role'], ['admin', 'Administrator']].forEach(function (pair) {
        var option = document.createElement('option');
        option.value = pair[0];
        option.textContent = pair[1];
        select.appendChild(option);
      });
      var current = lookupGroupRole(name);
      select.value = current === 'admin' ? 'admin' : 'user';

      select.addEventListener('change', function () {
        api('POST', '/api/admin/group-roles', { group: name, role: select.value })
          .then(function (data) {
            groupRoles = data.groupRoles || {};
            setStatus(select.value === 'admin'
              ? 'Everyone in ' + name + ' now holds the administrator role.'
              : name + ' no longer grants a role.', 'ok');
            load();
          })
          .catch(function (error) {
            setStatus(error.message, 'error');
            select.value = lookupGroupRole(name) === 'admin' ? 'admin' : 'user';
          });
      });

      row.appendChild(select);
      list.appendChild(row);
    });
  }

  function lookupGroupRole(name) {
    var found = '';
    Object.keys(groupRoles || {}).forEach(function (key) {
      if (key.toLowerCase() === name.toLowerCase()) found = groupRoles[key];
    });
    return found;
  }

  var groupRolesButton = document.querySelector('[data-admin-group-roles]');
  if (groupRolesButton) {
    groupRolesButton.addEventListener('click', function () {
      renderGroupRoles();
      openDialog('group-roles');
    });
  }

  var addButton = document.querySelector('[data-admin-add]');
  if (addButton) {
    addButton.addEventListener('click', function () {
      var form = document.querySelector('[data-add-form]');
      if (form) {
        form.reset();
        var meter = form.querySelector('[data-pw-meter]');
        if (meter) meter.setAttribute('data-score', '0');
      }
      openDialog('add');
    });
  }

  var refreshButton = document.querySelector('[data-admin-refresh]');
  if (refreshButton) {
    refreshButton.addEventListener('click', function () {
      if (refreshButton.disabled) return;
      var originalHtml = refreshButton.innerHTML;
      refreshButton.disabled = true;
      refreshButton.setAttribute('aria-busy', 'true');
      refreshButton.innerHTML = '<span class="spinner" aria-hidden="true"></span> Refreshing…';
      setStatus('');
      load().finally(function () {
        refreshButton.innerHTML = originalHtml;
        refreshButton.disabled = false;
        refreshButton.removeAttribute('aria-busy');
      });
    });
  }

  if (filterEl) filterEl.addEventListener('input', function () { render(cache); });
  if (onlyEl) onlyEl.addEventListener('change', function () { render(cache); });

  var addForm = document.querySelector('[data-add-form]');
  if (addForm) {
    addForm.addEventListener('submit', function (event) {
      event.preventDefault();
      var data = new FormData(addForm);
      api('POST', '/api/admin/users', {
        username: (data.get('username') || '').trim(),
        password: data.get('password') || '',
        role: data.get('role') || 'user'
      }).then(function (result) {
        closeDialogs();
        var name = result.user ? result.user.username : 'Account';
        setStatus(name + ' created. They will choose their own password at first sign-in.', 'ok');
        load();
      }).catch(function (error) { setStatus(error.message, 'error'); });
    });
  }

  var resetForm = document.querySelector('[data-reset-form]');
  if (resetForm) {
    resetForm.addEventListener('submit', function (event) {
      event.preventDefault();
      if (!resetTarget) return;
      var data = new FormData(resetForm);
      var target = resetTarget;
      api('PATCH', '/api/admin/users/' + encodeURIComponent(target.id), {
        password: data.get('password') || ''
      }).then(function () {
        closeDialogs();
        setStatus('Password reset for ' + target.username + '. They have been signed out.', 'ok');
        load();
      }).catch(function (error) { setStatus(error.message, 'error'); });
    });
  }

  load();
})();
