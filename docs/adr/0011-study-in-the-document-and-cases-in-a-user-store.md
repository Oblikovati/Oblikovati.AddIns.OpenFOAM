# Study in the Document, Cases in a User Store, and Runs with an Owner

The study belongs to the design and must move with the `.opd` file. The case is large and can be made again. We store the versioned **study envelope and its reported values in document attributes**, and the case in a **Case Store** in the user data folder, with the document ID and the study ID as path. Each local run has the add-in session as its owner. A stop has three steps: stop file, end signal to the process group (or stop of the container by name), and kill.

## Considered Options

- **Complete results in the document:** Rejected. The file grows by gigabytes, and each save becomes slow.
- **Case folder next to the document:** Rejected as the default. It fills shared folders and has problems with synchronization tools. The user can select it.
- **System temporary folder:** Rejected. The results are lost after a restart.
- **Local solver continues after the host closes:** Rejected in M1 to M5. It gives processes without an owner. The remote provider has this function by design.

## Consequences

- A document on a different computer has the setup and the numbers but not the fields. The panel says this and offers a new run.
- A lock file beside the case folder (`<study ID>.lock`) names the computer, the process, and the program that runs. It is not in the case folder, because each run replaces that folder. After a crash of the host, the next start ends the program that stays (a process or a container) and then makes a new case. It does not read the old run. It starts no second solver in the same folder as long as the lock names the program that stays (see the next two points), and it refuses a lock of a live process or of a different computer.
- A crash between the start of a program and the write of the lock leaves a program that the lock does not name. The next start then cannot find it, and two solvers can be in one folder.
- When a run cannot end its own program or container, its lock file stays and names the program. The report says so, no other program of the run starts, and the next start of the study ends the program first.
- The stop file is only for the solver. The other programs get the end signal at once.
- The engine of plan 1 has no document, so the path has the study ID only. The document ID comes with the host connection.
- A settings page shows the size for each study and removes cases after a confirmation.
- A stop signal to the Docker client does not stop the container. Each container therefore has a name that the add-in knows.
