
const ADMIN_API = "https://elan-boutique-booking.onrender.com/api/admin";

const appointmentsBody = document.getElementById("appointments-body");
const dashboardMessage = document.getElementById("dashboard-message");
const refreshButton = document.getElementById("refresh-button");
const searchInput = document.getElementById("search-input");
const statusFilter = document.getElementById("status-filter");
const dateFilter = document.getElementById("date-filter");
const clearFiltersButton = document.getElementById("clear-filters");
const resultsCount = document.getElementById("results-count");
const logoutButton = document.getElementById("logout-button");

let allBookings = [];

const ALLOWED_STATUSES = [
    "pending",
    "confirmed",
    "completed",
    "cancelled"
];

function field(object, ...names) {
    for (const name of names) {
        if (object[name] !== undefined && object[name] !== null) {
            return object[name];
        }
    }
    return "";
}

function setMessage(message, isError = false) {
    if (!dashboardMessage) return;

    dashboardMessage.textContent = message;
    dashboardMessage.classList.toggle("error", isError);
}

function formatDate(dateValue) {
    if (!dateValue) return "—";

    const date = String(dateValue).slice(0, 10);
    const parts = date.split("-");

    if (parts.length !== 3) return date;

    return new Date(
        Number(parts[0]),
        Number(parts[1]) - 1,
        Number(parts[2])
    ).toLocaleDateString("en-IN", {
        day: "2-digit",
        month: "short",
        year: "numeric"
    });
}

function formatTime(timeValue) {
    if (!timeValue) return "—";

    const parts = String(timeValue).slice(0, 5).split(":");

    if (parts.length !== 2) return String(timeValue);

    const hours = Number(parts[0]);
    const minutes = Number(parts[1]);

    if (!Number.isFinite(hours) || !Number.isFinite(minutes)) {
        return String(timeValue);
    }

    const suffix = hours >= 12 ? "PM" : "AM";
    const displayHour = hours % 12 || 12;

    return `${displayHour}:${String(minutes).padStart(2, "0")} ${suffix}`;
}

function normalizedStatus(booking) {
    return String(field(booking, "status", "Status") || "unknown")
        .trim()
        .toLowerCase();
}

function bookingId(booking) {
    return field(booking, "id", "ID", "booking_id", "BookingID", "BookingId");
}

function bookingDate(booking) {
    return String(
        field(booking, "booking_date", "BookingDate")
    ).slice(0, 10);
}

function customerName(booking) {
    return String(field(
        booking,
        "customer_name",
        "full_name",
        "CustomerName",
        "FullName"
    ));
}

function customerEmail(booking) {
    return String(field(
        booking,
        "customer_email",
        "email",
        "CustomerEmail",
        "Email"
    ));
}

function serviceName(booking) {
    return String(field(
        booking,
        "service_name",
        "ServiceName"
    ));
}

function startTime(booking) {
    return String(field(
        booking,
        "start_time",
        "StartTime"
    ));
}

function updateSummary() {
    const now = new Date();
    const today = [
        now.getFullYear(),
        String(now.getMonth() + 1).padStart(2, "0"),
        String(now.getDate()).padStart(2, "0")
    ].join("-");

    const confirmed = allBookings.filter(
        booking => normalizedStatus(booking) === "confirmed"
    );

    const cancelled = allBookings.filter(
        booking => normalizedStatus(booking) === "cancelled"
    );

    const upcoming = allBookings.filter(booking => {
        const status = normalizedStatus(booking);
        return bookingDate(booking) >= today && status !== "cancelled";
    });

    const totalElement = document.getElementById("total-count");
    const confirmedElement = document.getElementById("confirmed-count");
    const upcomingElement = document.getElementById("upcoming-count");
    const cancelledElement = document.getElementById("cancelled-count");

    if (totalElement) totalElement.textContent = allBookings.length;
    if (confirmedElement) confirmedElement.textContent = confirmed.length;
    if (upcomingElement) upcomingElement.textContent = upcoming.length;
    if (cancelledElement) cancelledElement.textContent = cancelled.length;
}

function createCell() {
    return document.createElement("td");
}

function createStatusBadge(status) {
    const badge = document.createElement("span");
    const safeStatus = status.replace(/[^a-z-]/g, "");

    badge.className = `status-badge ${safeStatus || "unknown"}`;
    badge.textContent = status.charAt(0).toUpperCase() + status.slice(1);

    return badge;
}

function createActionsCell(booking) {
    const cell = createCell();
    const container = document.createElement("div");
    container.className = "appointment-actions";

    const id = bookingId(booking);
    const currentStatus = normalizedStatus(booking);

    if (id === "") {
        const warning = document.createElement("span");
        warning.className = "action-feedback error";
        warning.textContent = "Missing appointment ID";
        container.appendChild(warning);
        cell.appendChild(container);
        return cell;
    }

    const select = document.createElement("select");
    select.className = "appointment-status-select";
    select.setAttribute(
        "aria-label",
        `Change status for ${customerName(booking) || "appointment"}`
    );

    ALLOWED_STATUSES.forEach(status => {
        const option = document.createElement("option");
        option.value = status;
        option.textContent = status.charAt(0).toUpperCase() + status.slice(1);
        select.appendChild(option);
    });

    select.value = ALLOWED_STATUSES.includes(currentStatus)
        ? currentStatus
        : "pending";

    const saveButton = document.createElement("button");
    saveButton.type = "button";
    saveButton.className = "appointment-save-button";
    saveButton.textContent = "Save";

    const feedback = document.createElement("span");
    feedback.className = "action-feedback";
    feedback.setAttribute("role", "status");
    feedback.setAttribute("aria-live", "polite");

    saveButton.addEventListener("click", async () => {
        const newStatus = select.value;
        const oldStatus = normalizedStatus(booking);

        if (newStatus === oldStatus) {
            feedback.className = "action-feedback";
            feedback.textContent = "No changes to save.";
            return;
        }

        if (newStatus === "cancelled") {
            const customer = customerName(booking) || "this customer";
            const date = formatDate(bookingDate(booking));
            const time = formatTime(startTime(booking));

            const confirmed = window.confirm(
                `Cancel this appointment?\n\n` +
                `Customer: ${customer}\n` +
                `Date: ${date}\n` +
                `Time: ${time}\n\n` +
                `The appointment will be marked as cancelled.`
            );

            if (!confirmed) {
                select.value = oldStatus;
                return;
            }
        }

        saveButton.disabled = true;
        select.disabled = true;
        saveButton.textContent = "Saving...";
        feedback.textContent = "";

        try {
            const response = await adminRequest(
                `/bookings/status?id=${encodeURIComponent(id)}`,
                {
                    method: "POST",
                    headers: {
                        "Content-Type": "application/json"
                    },
                    body: JSON.stringify({
                        status: newStatus
                    })
                }
            );

            const result = await response.json().catch(() => ({}));

            if (!response.ok) {
                throw new Error(
                    result.error ||
                    result.message ||
                    `Could not update status (HTTP ${response.status}).`
                );
            }

            feedback.className = "action-feedback success";
            feedback.textContent = "Saved successfully.";

            await loadBookings();

            setMessage(
                `Appointment #${id} updated to ${newStatus}.`
            );
        } catch (error) {
            console.error("Appointment status update failed:", error);

            feedback.className = "action-feedback error";
            feedback.textContent =
                error.message || "Could not save the new status.";

            select.value = oldStatus;
        } finally {
            saveButton.disabled = false;
            select.disabled = false;
            saveButton.textContent = "Save";
        }
    });

    container.append(select, saveButton, feedback);
    cell.appendChild(container);

    return cell;
}

function renderBookings() {
    if (!appointmentsBody) return;

    const searchTerm = (searchInput?.value || "").trim().toLowerCase();
    const selectedStatus = statusFilter?.value || "all";
    const selectedDate = dateFilter?.value || "";

    const filteredBookings = allBookings.filter(booking => {
        const searchValues = [
            customerName(booking),
            customerEmail(booking),
            serviceName(booking)
        ];

        const matchesSearch = searchValues.some(value =>
            value.toLowerCase().includes(searchTerm)
        );

        const status = normalizedStatus(booking);
        const matchesStatus =
            selectedStatus === "all" || status === selectedStatus;

        const matchesDate =
            !selectedDate || bookingDate(booking) === selectedDate;

        return matchesSearch && matchesStatus && matchesDate;
    });

    filteredBookings.sort((a, b) => {
        const dateComparison = bookingDate(b).localeCompare(bookingDate(a));
        if (dateComparison !== 0) return dateComparison;

        return startTime(b).localeCompare(startTime(a));
    });

    appointmentsBody.replaceChildren();

    if (filteredBookings.length === 0) {
        const row = document.createElement("tr");
        const cell = createCell();

        cell.colSpan = 6;
        cell.className = "empty-state";
        cell.textContent = allBookings.length === 0
            ? "No appointments have been recorded yet."
            : "No appointments match your filters.";

        row.appendChild(cell);
        appointmentsBody.appendChild(row);
    } else {
        filteredBookings.forEach(booking => {
            const row = document.createElement("tr");

            const customerCell = createCell();
            const name = document.createElement("span");
            name.className = "customer-name";
            name.textContent = customerName(booking) || "Customer";
            customerCell.appendChild(name);

            const emailValue = customerEmail(booking);
            if (emailValue) {
                const email = document.createElement("span");
                email.className = "customer-email";
                email.textContent = emailValue;
                customerCell.appendChild(email);
            }

            const serviceCell = createCell();
            serviceCell.textContent = serviceName(booking) || "—";

            const dateCell = createCell();
            dateCell.textContent = formatDate(bookingDate(booking));

            const timeCell = createCell();
            timeCell.textContent = formatTime(startTime(booking));

            const statusCell = createCell();
            statusCell.appendChild(
                createStatusBadge(normalizedStatus(booking))
            );

            const actionsCell = createActionsCell(booking);

            row.append(
                customerCell,
                serviceCell,
                dateCell,
                timeCell,
                statusCell,
                actionsCell
            );

            appointmentsBody.appendChild(row);
        });
    }

    if (resultsCount) {
        resultsCount.textContent =
            `Showing ${filteredBookings.length} of ${allBookings.length} appointments.`;
    }
}

async function adminRequest(path, options = {}) {
    const response = await fetch(`${ADMIN_API}${path}`, {
        ...options,
        credentials: "include",
        cache: "no-store",
        headers: {
            Accept: "application/json",
            ...(options.headers || {})
        }
    });

    if (response.status === 401) {
        window.location.replace("admin-login.html");
        throw new Error("Your session expired. Please sign in again.");
    }

    return response;
}

async function loadBookings() {
    if (!refreshButton) return;

    refreshButton.disabled = true;
    refreshButton.textContent = "Loading...";
    setMessage("Loading appointments...");

    try {
        const response = await adminRequest("/bookings");

        if (!response.ok) {
            const result = await response.json().catch(() => ({}));
            throw new Error(
                result.error || `The API returned HTTP ${response.status}.`
            );
        }

        const data = await response.json();

        if (!Array.isArray(data)) {
            throw new Error("The API response was not a bookings list.");
        }

        allBookings = data;
        updateSummary();
        renderBookings();
        setMessage("");
    } catch (error) {
        console.error("Admin dashboard error:", error);

        setMessage(
            `${error.message || "Unable to load appointments."} Check that the Go API is running.`,
            true
        );

        if (appointmentsBody) {
            appointmentsBody.replaceChildren();

            const row = document.createElement("tr");
            const cell = createCell();
            cell.colSpan = 6;
            cell.className = "empty-state";
            cell.textContent = "Appointments could not be loaded.";

            row.appendChild(cell);
            appointmentsBody.appendChild(row);
        }

        if (resultsCount) resultsCount.textContent = "";
    } finally {
        refreshButton.disabled = false;
        refreshButton.textContent = "↻ Refresh";
    }
}

async function checkAdminSession() {
    try {
        const response = await adminRequest("/session");

        if (!response.ok) {
            window.location.replace("admin-login.html");
            return false;
        }

        return true;
    } catch (error) {
        setMessage(
            error.message || "Could not verify your admin login.",
            true
        );
        return false;
    }
}

async function logout() {
    if (logoutButton) logoutButton.disabled = true;

    try {
        await fetch(`${ADMIN_API}/logout`, {
            method: "POST",
            credentials: "include",
            cache: "no-store"
        });
    } catch (error) {
        console.error("Logout request failed:", error);
    }

    window.location.replace("admin-login.html");
}

refreshButton?.addEventListener("click", loadBookings);
searchInput?.addEventListener("input", renderBookings);
statusFilter?.addEventListener("change", renderBookings);
dateFilter?.addEventListener("change", renderBookings);

clearFiltersButton?.addEventListener("click", () => {
    if (searchInput) searchInput.value = "";
    if (statusFilter) statusFilter.value = "all";
    if (dateFilter) dateFilter.value = "";
    renderBookings();
});

logoutButton?.addEventListener("click", logout);

async function startDashboard() {
    const authenticated = await checkAdminSession();

    if (authenticated) {
        await loadBookings();
    }
}

startDashboard();
