
const API_URL = "https://elan-boutique-booking.onrender.com/api/services";
const BOOKING_API_URL = "https://elan-boutique-booking.onrender.com/api/bookings";
const AVAILABILITY_API_URL = "https://elan-boutique-booking.onrender.com/api/availability";

// Match the IDs in your existing index.html.
const serviceSelect = document.getElementById("service");
const dateInput = document.getElementById("booking-date");
const timeSelect = document.getElementById("booking-time");
const bookingForm = document.getElementById("booking-form");

const servicesContainer = document.getElementById("service-grid");
const messageElement = document.getElementById("booking-message");

let services = [];
let availabilityRequestNumber = 0;

function getLocalToday() {
    const today = new Date();

    return [
        today.getFullYear(),
        String(today.getMonth() + 1).padStart(2, "0"),
        String(today.getDate()).padStart(2, "0")
    ].join("-");
}

function showMessage(message, type = "info") {
    if (!messageElement) {
        console.log(message);
        return;
    }

    messageElement.textContent = message;
    messageElement.className = `booking-message ${type}`;
}

function clearMessage() {
    if (!messageElement) return;

    messageElement.textContent = "";
    messageElement.className = "";
}

function getField(object, ...names) {
    for (const name of names) {
        if (object[name] !== undefined && object[name] !== null) {
            return object[name];
        }
    }

    return undefined;
}

function formatTime(time) {
    const [hours, minutes] = time.split(":").map(Number);
    const suffix = hours >= 12 ? "PM" : "AM";
    const displayHour = hours % 12 || 12;

    return `${displayHour}:${String(minutes).padStart(2, "0")} ${suffix}`;
}

function initializeDateInput() {
    if (!dateInput) return;

    dateInput.min = getLocalToday();

    if (!dateInput.value || dateInput.value < getLocalToday()) {
        dateInput.value = getLocalToday();
    }
}

function resetTimeOptions(message = "Choose a time") {
    if (!timeSelect) return;

    timeSelect.innerHTML = "";

    const placeholder = document.createElement("option");
    placeholder.value = "";
    placeholder.textContent = message;
    placeholder.disabled = true;
    placeholder.selected = true;

    timeSelect.appendChild(placeholder);
    timeSelect.disabled = true;
}

async function updateAvailableTimes() {
    const requestNumber = ++availabilityRequestNumber;

    resetTimeOptions("Checking available times...");
    clearMessage();

    if (!serviceSelect || !dateInput || !timeSelect) return;

    const serviceId = serviceSelect.value;
    const selectedDate = dateInput.value;

    if (!serviceId || !selectedDate) {
        resetTimeOptions("Choose a service and date");
        return;
    }

    if (selectedDate < getLocalToday()) {
        resetTimeOptions("Choose a valid date");
        showMessage("Please select today or a future date.", "error");
        return;
    }

    const [year, month, day] = selectedDate.split("-").map(Number);
    const dayOfWeek = new Date(year, month - 1, day).getDay();

    if (dayOfWeek === 0) {
        resetTimeOptions("Closed on Sundays");
        showMessage(
            "Élan Boutique is closed on Sundays. Please choose another date.",
            "info"
        );
        return;
    }

    try {
        const query = new URLSearchParams({
            date: selectedDate,
            service_id: serviceId
        });

        const response = await fetch(
            `${AVAILABILITY_API_URL}?${query.toString()}`
        );

        if (!response.ok) {
            throw new Error("Unable to retrieve available times.");
        }

        const data = await response.json();

        // Prevent an older request from overwriting newer selections.
        if (requestNumber !== availabilityRequestNumber) return;

        const availableTimes = Array.isArray(data.available_times)
            ? data.available_times
            : [];

        if (availableTimes.length === 0) {
            resetTimeOptions("No available times");
            showMessage(
                "No appointments are available for this service on that date. Please try another date.",
                "info"
            );
            return;
        }

        resetTimeOptions("Choose an available time");

        availableTimes.forEach((item) => {
            const time = typeof item === "string" ? item : item.time;

            if (!time) return;

            const option = document.createElement("option");
            option.value = time;
            option.textContent = formatTime(time);

            timeSelect.appendChild(option);
        });

        if (timeSelect.options.length > 1) {
            timeSelect.disabled = false;
        } else {
            resetTimeOptions("No available times");
            showMessage(
                "No appointments are available. Please choose another date.",
                "info"
            );
        }
    } catch (error) {
        if (requestNumber !== availabilityRequestNumber) return;

        console.error("Availability error:", error);

        resetTimeOptions("Unable to load times");
        showMessage(
            "Unable to load available times. Please check that the Go API is running.",
            "error"
        );
    }
}

function renderServices() {
    if (!servicesContainer || !serviceSelect) return;

    servicesContainer.innerHTML = "";
    serviceSelect.innerHTML = "";

    const placeholder = document.createElement("option");
    placeholder.value = "";
    placeholder.textContent = "Choose a service";
    placeholder.disabled = true;
    placeholder.selected = true;

    serviceSelect.appendChild(placeholder);

    services.forEach((service) => {
        const id = getField(service, "id", "ID");
        const name = getField(service, "name", "Name") || "Boutique Service";
        const description =
            getField(service, "description", "Description") || "";
        const price = getField(service, "price", "Price");
        const duration = getField(
            service,
            "duration_minutes",
            "durationMinutes",
            "DurationMinutes"
        );

        const option = document.createElement("option");
        option.value = String(id);
        option.textContent = name;

        serviceSelect.appendChild(option);

        const card = document.createElement("article");
        card.className = "service-card";

        const title = document.createElement("h3");
        title.textContent = name;
        card.appendChild(title);

        if (description) {
            const descriptionElement = document.createElement("p");
            descriptionElement.textContent = description;
            card.appendChild(descriptionElement);
        }

        if (price !== undefined) {
            const priceElement = document.createElement("p");
            const numericPrice = Number(price);

            priceElement.textContent = Number.isFinite(numericPrice)
                ? `₹${numericPrice.toLocaleString("en-IN")}`
                : `Price: ${price}`;

            card.appendChild(priceElement);
        }

        if (duration !== undefined) {
            const durationElement = document.createElement("p");
            durationElement.textContent = `${duration} minutes`;
            card.appendChild(durationElement);
        }

        const bookButton = document.createElement("button");
        bookButton.type = "button";
        bookButton.className = "button";
        bookButton.textContent = "Book This Service";

        bookButton.addEventListener("click", () => {
            serviceSelect.value = String(id);

            if (bookingForm) {
                bookingForm.scrollIntoView({
                    behavior: "smooth",
                    block: "start"
                });
            }

            updateAvailableTimes();
        });

        card.appendChild(bookButton);
        servicesContainer.appendChild(card);
    });
}

async function loadServices() {
    if (servicesContainer) {
        servicesContainer.textContent = "Loading services...";
    }

    try {
        const response = await fetch(API_URL);

        if (!response.ok) {
            throw new Error("Unable to load services.");
        }

        const data = await response.json();
        services = Array.isArray(data) ? data : [];

        if (services.length === 0) {
            servicesContainer.textContent =
                "No services are currently available.";

            resetTimeOptions("No services available");
            return;
        }

        renderServices();
        resetTimeOptions("Choose a service and date");
    } catch (error) {
        console.error("Services error:", error);

        if (servicesContainer) {
            servicesContainer.textContent =
                "Unable to load services. Please try again later.";
        }

        showMessage(
            "Could not load services. Check that the Go API is running.",
            "error"
        );
    }
}

async function handleBookingSubmit(event) {
    event.preventDefault();
    clearMessage();

    const nameInput = document.getElementById("customer-name");
    const emailInput = document.getElementById("customer-email");

    if (!nameInput || !emailInput) {
        showMessage("The customer name or email field is missing.", "error");
        return;
    }

    const fullName = nameInput.value.trim();
    const email = emailInput.value.trim();
    const serviceId = Number(serviceSelect.value);
    const bookingDate = dateInput.value;
    const startTime = timeSelect.value;

    if (!fullName || !email || !serviceId || !bookingDate || !startTime) {
        showMessage(
            "Please complete all fields and choose an available time.",
            "error"
        );
        return;
    }

    if (bookingDate < getLocalToday()) {
        showMessage("Please select today or a future date.", "error");
        return;
    }

    const payload = {
        full_name: fullName,
        email: email,
        service_id: serviceId,
        booking_date: bookingDate,
        start_time: startTime
    };

    const submitButton = bookingForm.querySelector(
        'button[type="submit"], input[type="submit"]'
    );

    if (submitButton) submitButton.disabled = true;

    try {
        const response = await fetch(BOOKING_API_URL, {
            method: "POST",
            headers: {
                "Content-Type": "application/json"
            },
            body: JSON.stringify(payload)
        });

        const responseText = await response.text();
        let result = {};

        if (responseText) {
            try {
                result = JSON.parse(responseText);
            } catch {
                result = { message: responseText };
            }
        }

        if (!response.ok) {
            throw new Error(
                result.error ||
                result.message ||
                "Booking failed. The time may no longer be available."
            );
        }

        showMessage(
            result.message || "Your appointment has been booked successfully!",
            "success"
        );

        bookingForm.reset();
        initializeDateInput();
        resetTimeOptions("Choose a service and date");

        // Clear the previous service selection after a successful booking.
        if (serviceSelect) serviceSelect.selectedIndex = 0;
    } catch (error) {
        console.error("Booking error:", error);

        showMessage(
            error.message || "Something went wrong. Please try again.",
            "error"
        );

        // Reload the available times after a failed booking attempt.
        await updateAvailableTimes();
    } finally {
        if (submitButton) submitButton.disabled = false;
    }
}

function initializeBookingPage() {
    initializeDateInput();

    if (serviceSelect) {
        serviceSelect.addEventListener("change", updateAvailableTimes);
    }

    if (dateInput) {
        dateInput.addEventListener("change", updateAvailableTimes);
    }

    if (bookingForm) {
        bookingForm.addEventListener("submit", handleBookingSubmit);
    }

    const yearElement = document.getElementById("year");

    if (yearElement) {
        yearElement.textContent = new Date().getFullYear();
    }

    loadServices();
}

document.addEventListener("DOMContentLoaded", initializeBookingPage);
