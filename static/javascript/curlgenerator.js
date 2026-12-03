const curlGeneratorDialog = document.getElementById('curlGenerator');
const urlInput = document.getElementById('url');
       urlInput.addEventListener('blur', function () {
           urlInput.reportValidity();
       })

document.addEventListener('DOMContentLoaded', () => {
    const addHeaderBtn = document.getElementById('add-header');
    const headersSection = document.getElementById('headers-section');
    const headerRows = document.getElementById('header-rows');
    const generateCurlBtn = document.getElementById('generate-curl');
    const curlOutput = document.getElementById('curl-output');
    const contentTypeDropdown = document.getElementById('content-type');
    const customContentTypeInput = document.getElementById('custom-content-type');
    const clearFieldsBtn = document.getElementById('clear-fields');
    const bodyInput = document.getElementById('request-body');
    const verboseCheckbox = document.getElementById('verbose');
    const insecureCheckbox = document.getElementById('insecure');
    const timeoutInput = document.getElementById('timeout');
    const urlInput = document.getElementById('url');


    contentTypeDropdown.addEventListener('change', () => {
        if (contentTypeDropdown.value === 'custom') {
            customContentTypeInput.style.display = 'block';
        } else {
            customContentTypeInput.style.display = 'none';
        }
    });

    addHeaderBtn.addEventListener('click', () => {
        const headerRow = document.createElement('div');
        headerRow.className = 'header-row rf-header-row';
        headerRow.innerHTML = `
        <wa-input size="s" label="Header Name" class="header-name"></wa-input>
        <wa-input size="s" label="Header Value" class="header-value"></wa-input>
        <wa-button size="s" variant="danger" class="remove-header">Remove</wa-button>`;
        headerRows.append(headerRow);

        headerRow.querySelector('.remove-header').addEventListener('click', () => {
            headerRow.remove();
        });
    });

    generateCurlBtn.addEventListener('click', () => {
        const method = document.getElementById('method').value;
        // wa-input returns null for an unset value, which used to end up as the
        // literal string "null" in the generated command.
        const url = document.getElementById('url').value || '';
        const body = document.getElementById('request-body').value;
        const verbose = document.getElementById('verbose').checked;
        const insecure = document.getElementById('insecure').checked;
        const timeout = document.getElementById('timeout').value;
        let contentType = contentTypeDropdown.value;


        let curlCommand = `curl -X ${method} "${url}"`;

        // Add Content-Type header if selected
        if (contentType) {
            curlCommand += ` -H "Content-Type: ${contentType}"`;
        }

        // If custom content-type is selected, use the custom input value
        if (contentType === 'custom') {
            contentType = customContentTypeInput.value;
        }


        // Headers
        const headerNames = document.querySelectorAll('.header-name');
        const headerValues = document.querySelectorAll('.header-value');
        headerNames.forEach((header, index) => {
            const name = header.value;
            const value = headerValues[index].value;
            if (name && value) {
                curlCommand += ` -H "${name}: ${value}"`;
            }
        });

        // Body (for POST, PUT, PATCH)
        if ((method === 'POST' || method === 'PUT' || method === 'PATCH') && body) {
            curlCommand += ` -d '${body}'`;
        }

        // Additional options
        if (verbose) {
            curlCommand += ' -v';
        }
        if (insecure) {
            curlCommand += ' -k';
        }
        if (timeout) {
            curlCommand += ` --max-time ${timeout}`;
        }

        // Update the cURL output
        curlOutput.innerHTML = curlCommand;
        // for copy button
        curlOutput.value = curlCommand;
    });

    clearFieldsBtn.addEventListener('click', () => {
        document.getElementById('method').value = 'GET';
        urlInput.value = '';
        bodyInput.value = '';
        verboseCheckbox.checked = false;
        insecureCheckbox.checked = false;
        timeoutInput.value = '';
        curlOutput.value = '';
        curlOutput.innerHTML = '//output command';
        contentTypeDropdown.value = 'application/json';
        customContentTypeInput.value = '';
        customContentTypeInput.style.display = 'none';

        const rows = document.querySelectorAll('.header-row');
        rows.forEach((headerRow, index) => {
          if (index > 0) {
            headerRow.remove();
          } else {
            headerRow.querySelector('.header-name').value = '';
            headerRow.querySelector('.header-value').value = '';
          }
        });

      });
});
