# AU QEC Form Filler

![Banner](screenshots/interface.png)

## Overview

AU QEC Form Filler is an automation tool designed to streamline the process of filling out various forms on the AU (Air University) QEC (Quality Enhancement Cell) portal. It simplifies the task of completing Course QEC forms, Teacher Evaluation forms, and Online Learning Feedback forms.

The latest Go release is recommended.

## Features

- **Automated Login:** Securely logs into the AU QEC portal.
- **Course QEC Forms:** Automatically fills out forms for all available subjects.
- **Teacher Evaluations:** Completes evaluation forms for all listed teachers.
- **Interactive Grading (New):** Assign specific grades (A, B, C, D) to individual teachers via an interactive terminal table.
- **Online Learning Feedback:** Submits feedback forms for all available courses.
- **Cross-Platform:** Runs on Windows, Linux, and macOS.

## Quick Start: Download Binaries (No Setup)

Binaries are available in the Releases section. You can run the tool directly without installing Go, Python, or Docker.

1. Open the [latest release](https://github.com/theeomega/au-qec-form-filler/releases/latest) on GitHub.
2. Download the binary matching your operating system:
   - **Windows:** `qec-windows.exe`
   - **Linux:** `qec-linux`
   - **macOS:** `qec-mac` for Intel or `qec-mac-apple-silicon` for Apple Silicon.
3. Run the file:
   - **Windows:** Double-click `qec-windows.exe`.
   - **Linux:** Open a terminal, grant permission (`chmod +x qec-linux`), and run (`./qec-linux`).
   - **macOS:** Open a terminal and make the downloaded file executable with `chmod +x`, then run it.
4. Read the AU security code in the browser preview, then enter it and your login credentials in the terminal. If sign-in fails, read the message before pressing Enter to close the program.

## Installation and Usage (For Developers)

If you prefer to run the code from source, you can use Docker, Go, or Python.

### Option 1: Using Docker (Recommended)

This method requires no dependency installation other than Docker.

1. Build and start the container:
    ```bash
    docker-compose up --build -d
    ```
2. Attach to the interactive terminal:
    ```bash
    docker attach au_qec_bot
    ```

### Option 2: Running from Source (Go)

Recommended for speed and the new interactive grading features.

**Requirements:**
- Go 1.21.6 or higher

**Steps:**

1. Navigate to the `go` directory:
    ```bash
    cd go
    ```

2. Run the application:
    ```bash
    go run .
    ```
   The preview displays the security code at its original size. If you are using a terminal without a desktop browser, the program shows a compact preview in the terminal. If AU pauses sign-in, wait for the portal to reopen before starting again.

### Option 3: Running from Source (Python)

The legacy version of the script.

**Requirements:**
- Python 3.6+
- Libraries: `requests`, `beautifulsoup4`, `rich`

**Steps:**
1. Install dependencies:
    ```bash
    pip install -r requirements.txt
    ```
2. Run the script:
    ```bash
    python o2mation.py
    ```
   The script opens the security code image in your browser and prints its temporary path so you can also open it manually.

![Filled](screenshots/filled.png)

## License

This project is [licensed](https://github.com/Aw4iskh4n/au-qec-form-filler/blob/main/LICIENSE).

## Contributing

Contributions are welcome! Please open an issue or submit a pull request for any improvements or bug fixes.

**Disclaimer:** This tool is intended for educational purposes only. Use it responsibly and at your own risk.
