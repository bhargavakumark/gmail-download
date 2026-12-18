# Gmail Automation Tool

## Overview

This tool uses the Gmail API to process messages that match labels and
subject filters. For each matching message it can download attachments,
save the message as a PDF, mark the message as read, and delete the
message. Actions are defined in a JSON configuration file.

## Features

- Filter emails by Gmail label and subject terms.
- Download attachments to a directory.
- Download only attachments whose filename matches a regular expression.
- Decrypt password protected PDFs.
- Rename saved files with a filename pattern.
- Save the email body as a PDF.
- Mark processed emails as read.
- Delete emails after processing.
- Skip an email when the matching attachment count is not as expected.

## Prerequisites

- Go is installed and configured.
- A Google Cloud project with the Gmail API enabled.
- OAuth client credentials for a Desktop App.
- The `auth-config` tool, used to store credentials and tokens.
- Google Chrome, at
  `/Applications/Google Chrome.app/Contents/MacOS/Google Chrome`, only
  needed when `save_as_pdf` renders an HTML email.

### Create Google OAuth credentials

Gmail API access belongs to a Google Cloud project. You can use an
existing project or create a new one.

1. Open `https://console.cloud.google.com` and create a project, or select
   an existing project.
2. Search for `APIs and Services`, select `Enable APIs and Services`, and
   enable `Gmail API`. This lets the project call the Gmail API. It does
   not grant access to any Gmail account.
3. Follow the Google documentation to create OAuth credentials:
   [Create Credentials](https://developers.google.com/workspace/guides/create-credentials#choose_the_access_credential_that_is_right_for_you).
4. In the console, search for `OAuth consent screen`. For `User Type`,
   select `External` if `Internal` is not available.
   1. Enter an app name, such as `gmail-download`.
   2. Enter your email address for `User support email`.
   3. Enter your email address for `Developer contact information`.
   4. Click `Save and Continue`.
   5. Click `Save and Continue` on the scopes page.
   6. In `Test Users`, add your email address and click `Save and Continue`.
5. In the left menu, open `API and Services`, then `Credentials`.
   1. Click `Create Credentials` and select `OAuth Client ID`.
   2. Select `Desktop App`.
6. Keep the generated client ID and client secret for the next section.

### Store credentials and token

`auth-config` stores the OAuth client credentials and tokens in
`~/.config/google/config.json`. `gmail-download` reads this file and
never opens a browser.

1. `auth-config google setup --grant readonly --account <email>` stores
   the OAuth client credentials for the account.
2. `auth-config google setup --grant gmail-write --account <email>`
   grants the `https://mail.google.com/` scope and saves the token under
   the `gmail-write` alias.

On each run, `gmail-download` loads the `gmail-write` token for
`GMAIL_USER` and refreshes the access token when needed. If Google rejects
the refresh token, auth-config clears only that stored refresh token and
the run fails with the setup command to run again.

### Environment variables

- `GMAIL_USER`: Gmail user ID, usually your email address. Must match the
  account that owns the `gmail-write` token.
- `GMAIL_ACTION_CONFIG`: Path to the JSON configuration file.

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

Create a JSON file that defines actions for each label. Example:

```json
{
  "label_actions": [
    {
      "label": "INBOX",
      "actions": [
        {
          "subject_filter": "Invoice",
          "download_attachment": true,
          "attachment_name_filter": "\\.pdf$",
          "mark_as_read": true,
          "delete_email": false,
          "save_to": "/path/to/save",
          "pdf_password": "yourpassword",
          "filename_pattern": "Invoice.{YYYY}.{MM}.{original}",
          "save_as_pdf": false,
          "expected_attachment_count": 1
        }
      ]
    }
  ]
}
```

### Configuration fields

Each entry in `label_actions` has a `label` and a list of `actions`. Each
action accepts these fields:

- `label`: Gmail label to select messages, for example `INBOX` or a
  custom label.
- `subject_filter`: Words sent to Gmail search. Gmail returns messages
  whose subject contains these terms.
- `download_attachment`: Set to `true` to download attachments.
- `attachment_name_filter`: Optional regular expression. A regular
  expression is a text pattern. Only attachments whose filename matches
  the pattern are downloaded. Example: `\.pdf$` matches names ending in
  `.pdf`.
- `expected_attachment_count`: Optional number. When greater than `0`,
  the email is processed only when the count of attachments matching
  `attachment_name_filter` equals this number. When the count is
  different, the message is skipped: no download, no mark as read, and no
  delete. `0` or an absent field disables this check. A negative value
  stops the run with an error.
- `mark_as_read`: Set to `true` to remove the `UNREAD` label after
  processing.
- `delete_email`: Set to `true` to delete the message after processing.
- `save_to`: Directory for downloaded files and PDFs. The directory must
  already exist. The run fails if it does not exist.
- `pdf_password`: Optional password to decrypt downloaded PDF files.
- `filename_pattern`: Optional pattern for the saved filename. Supports
  these placeholders, replaced from the email `Date` header:
  - `{date}`: `YYYY-MM-DD_HH-MM-SS`
  - `{YYYY}`: four digit year
  - `{MM}`: two digit month
  - `{original}`: original attachment filename. For a saved email PDF this
    is empty.
  When a pattern uses a date placeholder and the `Date` header cannot be
  parsed, the run fails with an error.
- `save_as_pdf`: Set to `true` to save the email body as a PDF. The tool
  searches the message body parts, including multipart bodies. If an HTML
  body exists, it renders the HTML with headless Google Chrome. If only a
  plain text body exists, it writes the text with gofpdf. Without
  `filename_pattern`, the PDF name is `email_<date>_<id>.pdf`.

When `download_attachment` is `true` and no attachment is saved for a
message, the tool skips `mark_as_read` and `delete_email` for that message
and logs a line.

## Usage

Set the environment variables:

```bash
export GMAIL_USER=your-email@gmail.com
export GMAIL_ACTION_CONFIG=/path/to/config.json
```

Run the tool:

```bash
./gmail-download
```
