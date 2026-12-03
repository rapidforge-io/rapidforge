// Light/dark switching is class-based in Web Awesome: wa-light / wa-dark on <html>.
function setTheme(theme) {
    const root = document.documentElement;

    if (theme === 'dark') {
        root.classList.add('wa-dark');
        root.classList.remove('wa-light');
        root.setAttribute('data-theme', 'dark');

        // todo fix this
        // if (typeof editor !== 'undefined' && editor !== null) {
        //     editor.setOption('theme', 'dracula');
        // }
    } else {
        root.classList.add('wa-light');
        root.classList.remove('wa-dark');
        root.setAttribute('data-theme', 'light');

        // if (typeof editor !== 'undefined' && editor !== null) {
        //     editor.setOption('theme', 'default');
        // }
    }

    localStorage.setItem('theme', theme);
}
