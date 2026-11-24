git-remote-rsync
================

A Git remote helper that uses rsync to fetch Git objects from read-only
rsync daemon repositories.

The main reason of this is to make Git repositories easy to host on weak
devices, like Raspberry Pi 1B or Pi Zero W, without requiring a
dedicated Git server process.

.. image:: GopherGitRemoteRsync.png
   :alt: Gopher!
   :width: 1024px
   :align: center

Features
--------

* Fetch Git objects using rsync.
* Discover branches, tags, and symbolic references.
* Support SHA-1 and SHA-256 object IDs.
* Verify requested objects after transfer.
* Display transfer progress on standard error.
* Work with read-only rsync daemon modules.

Requirements
------------

* Git
* Go
* rsync

Building
--------

Clone the repository and build the helper:

.. code-block:: console

   git clone https://codeberg.org/cacioandpepe/git-remote-rsync.git
   cd git-remote-rsync
   go build -o git-remote-rsync ./cmd/git-remote-rsync

Install the executable somewhere in your ``PATH``. For example:

.. code-block:: console

   install -Dm755 git-remote-rsync ~/.local/bin/git-remote-rsync

Usage
-----

Git remote helpers are invoked using the ``<transport>::<address>``
syntax. The double colon is important: it tells Git to invoke
``git-remote-rsync``.

Clone a repository:

.. code-block:: console

   git clone rsync::rsync://example.com/linux.git

Fetch updates:

.. code-block:: console

   git fetch origin

Hosting
-------

Export a bare Git repository through an rsync daemon module configured
as read-only.

For example, an rsync daemon configuration:

.. code-block:: ini

   [linux.git]
       path = /srv/git/linux.git
       read only = yes
       list = yes

Clients can then clone it using:

.. code-block:: console

   git clone rsync::rsync://example.com/linux.git

Limitations
-----------

* The helper currently supports fetching only; pushing is not supported.
* The remote must be accessible through an rsync daemon.
* The helper transfers the repository's object directory and verifies
  that requested objects are available.

Fedora (COPR)
-------------

Prebuilt RPM packages are available from the
`git-remote-rsync COPR repository
<https://copr.fedorainfracloud.org/coprs/cacioandpepe/git-remote-rsync/>`_.

Enable the repository and install the package:

.. code-block:: console

   sudo dnf copr enable cacioandpepe/git-remote-rsync
   sudo dnf install git-remote-rsync

To verify the installation:

.. code-block:: console

   git-remote-rsync --version

License
-------

This project is licensed under the MIT License. See ``LICENSE``.
