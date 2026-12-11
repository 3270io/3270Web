(() => {
  const trigger = document.querySelector('[data-disconnect-open]');
  const modal = document.querySelector('[data-disconnect-modal]');
  if (!trigger || !modal) {
    return;
  }

  const closeButtons = modal.querySelectorAll('[data-disconnect-close]');
  // The header also carries a [data-disconnect-close] ("Close"); the one that
  // sits beside the confirm button is the Cancel.
  const cancelButton = modal.querySelector('.modal-actions [data-disconnect-close]');
  const description = modal.querySelector('#disconnect-modal-desc');

  // Which session this ends, by name.
  //
  // Disconnect has only ever ended the one you are looking at, and the others
  // keep running — but with a row of tabs above it, "Are you sure you want to
  // disconnect?" does not say which one it means, and the answer matters most
  // to somebody with three open. Written when the dialog opens rather than
  // rendered with the page, because switching tabs does not reload it.
  const describe = () => {
    if (!description) {
      return;
    }
    const tabs = window.ThreeSeventyWeb &&
      window.ThreeSeventyWeb.sessionTabs &&
      typeof window.ThreeSeventyWeb.sessionTabs.list === 'function'
      ? window.ThreeSeventyWeb.sessionTabs.list()
      : [];
    const current = tabs.filter((tab) => tab.active)[0];
    if (!current) {
      description.textContent = 'Are you sure you want to disconnect?';
      return;
    }
    const name = current.label || current.target || 'this session';
    const others = tabs.length - 1;
    if (others === 1) {
      description.textContent = 'Disconnect from ' + name + '? Your other session stays open.';
    } else if (others > 1) {
      description.textContent = 'Disconnect from ' + name + '? Your other ' + others + ' sessions stay open.';
    } else {
      description.textContent = 'Disconnect from ' + name + '?';
    }
  };

  // Focus, the Tab trap, the background scroll lock and the focus restore all
  // belong to pushModal/popModal — see modal-utils.js. Ending the session is
  // the one thing here worth an explicit initial focus, and it is the safe
  // action's: an Enter or Space pressed by reflex as the dialog appears must
  // keep the session, not end it. (This used to focus the confirm button, which
  // made it the only destructive confirmation that did.)
  // ask() borrows this dialog for another question of the same shape: a title,
  // a consequence, and an action that is not the default. `pending` is what
  // the confirm button then runs instead of posting to /disconnect.
  const title = modal.querySelector('#disconnect-modal-title');
  const confirmButton = modal.querySelector('[data-disconnect-confirm]');
  const confirmForm = confirmButton.closest('form');
  const headerClose = modal.querySelector('.modal-close');
  let pending = null;

  const ask = (options) => {
    openModal();
    title.textContent = options.title;
    description.textContent = options.text;
    confirmButton.textContent = options.confirm;
    // "Close" beside "Close session" reads as the same thing.
    headerClose.hidden = true;
    pending = options.onConfirm;
  };

  const openModal = (event) => {
    if (event) {
      event.preventDefault();
    }
    pending = null;
    headerClose.hidden = false;
    title.textContent = 'Disconnect';
    confirmButton.textContent = 'Disconnect';
    describe();
    modal.hidden = false;
    if (window.ThreeSeventyWeb && window.ThreeSeventyWeb.pushModal) {
      window.ThreeSeventyWeb.pushModal(modal, closeModal, { initialFocus: cancelButton || undefined });
    } else if (cancelButton) {
      cancelButton.focus();
    }
  };

  const closeModal = () => {
    modal.hidden = true;
    if (window.ThreeSeventyWeb && window.ThreeSeventyWeb.popModal) {
      window.ThreeSeventyWeb.popModal(modal);
    } else {
      trigger.focus();
    }
  };

  trigger.addEventListener('click', openModal);

  confirmForm.addEventListener('submit', (event) => {
    if (!pending) {
      return;
    }
    event.preventDefault();
    const run = pending;
    closeModal();
    run();
  });

  window.ThreeSeventyWeb = window.ThreeSeventyWeb || {};
  window.ThreeSeventyWeb.askBeforeEnding = ask;

  closeButtons.forEach((button) => {
    button.addEventListener('click', closeModal);
  });

  modal.addEventListener('click', (event) => {
    if (event.target === modal) {
      closeModal();
    }
  });
})();
