# Gmail Automation Tool

## Overview

This tool automates various tasks for Gmail accounts using the Gmail API. It allows users to configure actions for specific email labels, such as downloading attachments, marking emails as read, saving emails as PDFs, or deleting emails. The configuration is defined via a JSON file, enabling flexibility and customization.

A simple program to download emails from gmail and save them to local folder. And optionally delete them from gmail

## Features

- **Filter Emails by Label and Subject**: Process emails based on specific Gmail labels and subject filters.
- **Download Attachments**: Save email attachments to a specified directory.
- **Filter Attachments by Name**: Download attachments only if their filenames match specified patterns (e.g., files ending with .pdf).
- **Save Emails as PDFs**: Save email content as PDF files with unique filenames.
- **Mark Emails as Read**: Automatically mark processed emails as read.
- **Delete Emails**: Remove emails from the inbox.
- **Secure PDF Processing**: Decrypt PDFs using a provided password.
- **Customizable Filename Patterns**: Rename downloaded files based on email date and a configurable pattern.a

## Prerequisites

Go Environment: Ensure Go is installed and configured.

### Google cloud project and API credentials

Gmail API access is bound to a google cloud project. You can use any existing google cloud project tied to your gmail.com address, or create a new project. 

1. Visit `https://console.cloud.google.com` with your gmail identity and create a new project or use an existing project.
2. Search for `APIs and Services` and visit `Enable APIs and Services` and enable `Gmail API` service. This allows API calls to gmail service on this project. This grants API acesss, not access to actual gmail account.
3. As per google cloud documentation here [Create Credentials](https://developers.google.com/workspace/guides/create-credentials#choose_the_access_credential_that_is_right_for_you), you would need to use OAuth based login to request access to email.
4. In console search for `OAuth consent screen`, you will be provided an option of `User Type` as `Internal` or `External`. If you are not a workspace user, you will not have an option to use `Internal`. Select `External`.
  1. Give some dummy value for `App name` like `gmail-download`.
  2. Give `User support email` as you personal email address.
  3. Give `Developer contact information` as your personal email address.
  4. Click `Save and Continue` to next page.
  5. Click `Save and Continue` in the scopes page.
  6. In `Test Users` screen, add a new user with your personal email address. `Save and Continue`.
5. On the left pane of `API and Services`, select `Credentials`.
  1. Click `Create Credentials`, and select `OAuth Client ID`.
  2. Choose `Desktop App`.
6. Add the OAuth client credentials through `zerodha-trading auth setup --google`, which stores them in `~/.config/google/config.json`.


### Gmail Token

OAuth setup lives in `auth-config`. Run its commands there; `gmail-download` reads the stored token from `~/.config/google/config.json` via the shared package and never opens a browser.

1. `auth-config google setup --grant readonly --account <email>` stores the OAuth client credentials for the account.
2. `auth-config google setup --grant gmail-write --account <email>` grants the `https://mail.google.com/` scope and saves it under the `gmail-write` alias.

On each run, `gmail-download` loads the `gmail-write` token for `GMAIL_USER` and refreshes the access token when needed. If Google rejects the refresh token, auth-config clears only that stored refresh token and the run fails with the setup command to run again.

### Environment Variables:

* `GMAIL_USER`: Gmail user ID (usually your email address). Must match the account that owns the `gmail-write` token.
* `GMAIL_ACTION_CONFIG`: Path to the JSON configuration file.

## Installation

Clone the repository:

```bash
git clone https://github.com/bhargavakumark/gmail-download
cd gmail-download
```

Build the executable:

```bash
go build -o gmail-download
```

## Configuration

Create a JSON configuration file (e.g., config.json) to define actions for specific labels. Here's an example:

```
{
  "label_actions": [
    {
      "label": "INBOX",
      "actions": [
        {
          "subject_filter": "Invoice",
          "download_attachment": true,
          "mark_as_read": true,
          "delete_email": false,
          "save_to": "/path/to/save",
          "pdf_password": "yourpassword",
          "filename_pattern": "{date}_{original}",
          "save_as_pdf": true
        }
      ]
    }
  ]
}
```

### Configuration Fields

* **label**: Gmail label to filter emails (e.g., "INBOX" or custom labels).
* **subject_filter**: A string to filter emails by subject.
* **download_attachment**: Whether to download attachments (true/false).
* **attachment_name_filter**: A regex pattern to filter attachments by their filenames (e.g., `"\.pdf$"` for files ending with `.pdf`).
* **mark_as_read**: Mark the email as read after processing (true/false).
* **delete_email**: Delete the email after processing (true/false).
* **save_to**: Directory to save downloaded files or PDFs.
* **pdf_password**: Password to decrypt PDFs (leave empty if not needed).
* **filename_pattern**: Pattern for naming files (supports {date} and {original} placeholders).
* **save_as_pdf**: Save the email content as a PDF (true/false).

## Usage

Set up the environment variables:

```bash
export GMAIL_USER=your-email@gmail.com
export GMAIL_ACTION_CONFIG=/path/to/config.json
```

Run the tool:

```bash
./gmail-download
```

## OAuth Scopes

The tool uses the `gmail-write` token from `~/.config/google/config.json`, granted with `https://mail.google.com/`. That scope covers reading messages, marking them as read, and deleting them. Scope selection happens during `auth-config google setup --grant gmail-write`, not at runtime.

