# Epic E10: Integration with the Other Oblikovati Add-Ins

**Sources:** Generative `interop.FlowStudy` and issue #24, Elmer issue #25, CalculiX issue #77, OpenVSP ADR-0010, MotorDesigner, MCPBridge, Oblikovati issue #4415.

---

## F10.1 — Generative to Flow (M1)

### User Stories

- **US-10.01:** As a designer, I want to send a generated manifold to Flow and press **Solve**, so that I verify a design without a new selection of faces.

### Functional Requirements and Acceptance Criteria

- `flow.importStudy` accepts the present Generative `FlowStudy` (format 1): fluid, ports, and conditions. The promoted solid is the wall.
- Each port binds to an opening by its face key. If a key does not resolve, only that opening is incomplete, and the panel shows the port center from the study.
- The reply is immediate and gives a job number. The sender can read the state and the reported values.
- Generative needs a small change to use this target. Until then, the user can import the study file.

---

## F10.2 — Flow to CalculiX (M3)

### User Stories

- **US-10.02:** As an engineer, I want to use the flow pressure and temperature as loads in a CalculiX study, so that I can check the stress of a housing.

### Functional Requirements and Acceptance Criteria

- The hand-off has, for each face key, sample points with pressure in MPa and, if available, temperature. The coordinates are in the frame of the document.
- The receiver maps the samples to its own mesh. Flow compares the total force on each face with the value that the receiver reports. The limit is 2 %.
- The hand-off names the study, the outcome, and the geometry fingerprint. Loads from a result that is not **Complete** need a confirmation.
- This needs a new method in CalculiX. Until it exists, Flow writes the same content to a file.

---

## F10.3 — Flow and Elmer (M4)

### User Stories

- **US-10.03:** As an engineer, I want to know when to use Elmer and when to use Flow, so that I select the correct tool.
- **US-10.04:** As an engineer, I want to solve one laminar case with the two solvers and compare, so that I trust the result.

### Functional Requirements and Acceptance Criteria

- Flow is for turbulent, external, and conjugate flow. Elmer stays the tool for coupled electromagnetic, structural, and low-speed laminar problems. The help page says this.
- A test runs the same laminar pipe in the two add-ins and compares the pressure gradient.
- Heat-transfer coefficients and reference temperatures can go to an Elmer thermal study.

---

## F10.4 — OpenVSP, MotorDesigner, and PartDesigner (M3 OpenVSP, M4 motor)

### User Stories

- **US-10.05:** As an aircraft designer, I want to send an OpenVSP vehicle with its reference area, chord, and flight condition to Flow, so that I can compare the panel method with a viscous solution.
- **US-10.06:** As a motor designer, I want to send winding and iron losses to a cooling study.

### Functional Requirements and Acceptance Criteria

- Coefficients use the reference values of the sender. The report shows these values.
- Losses arrive in watts for each body key.
- No add-in imports the code of a different add-in. The interface is JSON through the host.

---

## F10.5 — Automation, Scripts, and Agents (M1)

### User Stories

- **US-10.07:** As a script author, I want to create, run, and read a study without the user interface.
- **US-10.08:** As a user of an AI agent, I want the agent to run a study through MCPBridge and get the same readiness messages as I do.

### Functional Requirements and Acceptance Criteria

- Methods: `flow.importStudy`, `flow.getStudy`, `flow.checkStudy`, `flow.run`, `flow.stop`, `flow.jobStatus`, `flow.reportedValues`, `flow.exportCase`, and one method for the ready runtimes. Its name is not decided.
- `automation.describe`, the reserved method of `Oblikovati.API` v0.172.0, lists these methods. The entry of each method has a summary, a JSON Schema of its arguments, and an effect (`readOnly`, `additive`, or `destructive`). The schema has the format numbers that the method accepts ([ADR-0012](../adr/0012-versioned-automation-for-hand-offs.md)).
- Each method that starts work returns a job number at once.
- A caller that sends an unknown format version gets an error that names the versions supported.
- Automation cannot give a program name, a shell text, or raw dictionary code. See **F11.2**.
