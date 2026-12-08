"""Real HTTP/Git/Recoll flow against an isolated Go workspace fixture."""
import json
import os
from pathlib import Path
import subprocess
from urllib.parse import parse_qs, urlparse

from selenium import webdriver
from selenium.webdriver.common.action_chains import ActionChains
from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys
from selenium.webdriver.support.ui import WebDriverWait
from selenium.webdriver.support import expected_conditions as conditions


base = os.environ['BASE_URL']
docs = Path(os.environ['TRANSFER_DOCUMENTS'])
bare = os.environ['TRANSFER_GIT']
original = (docs / 'published/source.html').read_bytes()


def git(*args):
    return subprocess.check_output(['git', '--git-dir=' + bare, *args], text=True).strip()


options = webdriver.ChromeOptions()
for arg in ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage', '--window-size=1440,1000']:
    options.add_argument(arg)
browser = webdriver.Chrome(options=options)
wait = WebDriverWait(browser, 30)


def get(selector):
    return browser.find_element(By.CSS_SELECTOR, selector)


def ready():
    wait.until(lambda _: get('#document-transfer-dialog').get_property('open') and get('#transfer-confirm').is_enabled())


def path(value):
    field = get('[name=path]')
    height = get('#document-transfer-dialog').rect['height']
    field.send_keys(Keys.CONTROL, 'a')
    field.send_keys(value)
    assert field.get_property('value') == value, 'preview must not interrupt typing'
    assert get('#transfer-confirm').is_enabled() is False
    assert abs(get('#document-transfer-dialog').rect['height'] - height) < 1


def diagram():
    frame = wait.until(lambda _: get('.wiki-body iframe'))
    assert frame.get_attribute('sandbox') == ''
    browser.switch_to.frame(frame)
    try:
        wait.until(lambda _: browser.find_elements(By.TAG_NAME, 'svg'))
        assert '开始' in get('body').text
    finally:
        browser.switch_to.default_content()


def readonly():
    assert not browser.find_elements(By.CSS_SELECTOR, '.cm-editor,#draftnote-edit')
    assert len(browser.find_elements(By.CSS_SELECTOR, '.main h1')) == 1
    assert not browser.find_elements(By.CSS_SELECTOR, '.document-heading h1')
    assert browser.find_elements(By.CSS_SELECTOR, '.wiki-body table td')
    assert not browser.execute_script('return !!window.pwned')
    diagram()


try:
    browser.get(base + '/view?p=published/source.html')
    wait.until(lambda _: get('[data-transfer-kind=copy]').is_enabled())
    ActionChains(browser).move_to_element(get('.brand')).perform()
    wait.until(lambda _: browser.execute_script('var e=document.querySelector("[data-transfer-kind=copy]");return !e.matches(":hover") && e.getAnimations().every(a => a.playState === "finished")'))
    copy_color = get('[data-transfer-kind=copy]').value_of_css_property('background-color')
    readonly()
    browser.execute_script('window.savedSidebar=document.querySelector(".sidebar");window.savedFiles=document.querySelector("[data-nav-tree=files]")')
    before = git('rev-parse', 'refs/heads/draftnote')
    get('[data-transfer-kind=copy]').click()
    ready()
    assert get('#transfer-confirm').text == '确认转入'
    get('#transfer-cancel').click()
    assert git('rev-parse', 'refs/heads/draftnote') == before
    get('[data-transfer-kind=copy]').click()
    ready()
    get('#transfer-confirm').click()
    wait.until(lambda _: '/draftnote/edit?' in browser.current_url and browser.find_elements(By.CSS_SELECTOR, '.cm-content'))
    note_id = parse_qs(urlparse(browser.current_url).query)['id'][0]
    assert len(browser.find_elements(By.ID, 'document-transfer-dialog')) == 1
    assert (docs / 'published/source.html').read_bytes() == original
    assert browser.execute_script('return savedSidebar===document.querySelector(".sidebar") && savedFiles===document.querySelector("[data-nav-tree=files]")')
    note = json.loads(git('show', 'refs/heads/draftnote:notes/' + note_id + '.json'))
    body = ''.join(note['body'])
    assert '**粗体**' in body and 'mermaid' in body, repr(body)
    editor = get('.cm-content')
    editor.click()
    editor.send_keys(Keys.CONTROL, 'a')
    editor.send_keys(body + '\n\ntransferbrowseruniquetoken\n')
    get('#draftnote-save').click()
    wait.until(lambda _: '/draftnote/note?id=' + note_id in browser.current_url and not browser.find_elements(By.ID, 'draftnote-edit'))
    wait.until(lambda _: browser.find_elements(By.CSS_SELECTOR, '[data-transfer-kind=publish]') and get('[data-transfer-kind=publish]').is_enabled())
    ActionChains(browser).move_to_element(get('.brand')).perform()
    wait.until(lambda _: browser.execute_script('var e=document.querySelector("[data-transfer-kind=publish]");return !e.matches(":hover") && e.getAnimations().every(a => a.playState === "finished")'))
    assert get('[data-transfer-kind=publish]').value_of_css_property('background-color') == copy_color
    assert get('[data-note-delete]').is_enabled()
    get('[data-transfer-kind=publish]').click()
    ready()
    assert not get('[name=overwrite]').is_selected()
    assert not get('[name=delete_draftnote]').is_selected()
    before = git('rev-parse', 'refs/heads/draftnote')
    path('published/取消目录/取消.md')
    ready()
    assert not (docs / 'published/取消目录').exists()
    get('#transfer-cancel').click()
    assert not (docs / 'published/取消目录').exists()
    assert git('rev-parse', 'refs/heads/draftnote') == before
    get('[data-transfer-kind=publish]').click()
    ready()
    path('published/新目录/深层/browser.md')
    ready()
    assert not (docs / 'published/新目录').exists()
    get('#transfer-confirm').click()
    wait.until(lambda _: '/view?' in browser.current_url and 'browser.md' in browser.current_url)
    readonly()
    assert 'transferbrowseruniquetoken' in (docs / 'published/新目录/深层/browser.md').read_text()
    git('cat-file', '-e', 'refs/heads/draftnote:notes/' + note_id + '.json')
    assert browser.execute_script('return savedSidebar===document.querySelector(".sidebar")')
    before_delete = git('rev-parse', 'refs/heads/draftnote')
    get('[data-transfer-kind=delete]').click()
    ready()
    assert get('#transfer-confirm').text == '删除文档'
    assert get('[name=path]').get_property('readOnly')
    assert not get('[name=delete_draftnote]').is_displayed()
    get('#transfer-cancel').click()
    assert (docs / 'published/新目录/深层/browser.md').is_file()
    assert git('rev-parse', 'refs/heads/draftnote') == before_delete
    get('[data-transfer-kind=delete]').click()
    ready()
    get('#transfer-confirm').click()
    wait.until(lambda _: urlparse(browser.current_url).path == '/' and not get('#document-transfer-dialog').get_property('open'))
    assert not (docs / 'published/新目录/深层/browser.md').exists()
    assert git('rev-parse', 'refs/heads/draftnote') == before_delete
    git('cat-file', '-e', 'refs/heads/draftnote:notes/' + note_id + '.json')
    browser.execute_script('window.wikiWorkspaceNavigation.open(arguments[0])', '/draftnote/note?id=' + note_id)
    wait.until(lambda _: browser.find_elements(By.CSS_SELECTOR, '[data-transfer-kind=publish]') and get('[data-transfer-kind=publish]').is_enabled())
    get('[data-transfer-kind=publish]').click()
    ready()
    path('published/source.html')
    wait.until(lambda _: not get('#transfer-confirm').is_enabled() and bool(get('#transfer-status').text))
    assert (docs / 'published/source.html').read_bytes() == original
    get('[name=overwrite]').click()
    ready()
    get('[name=delete_draftnote]').click()
    ready()
    get('#transfer-confirm').click()
    wait.until(lambda _: '/view?' in browser.current_url and 'source.html' in browser.current_url)
    readonly()
    assert 'transferbrowseruniquetoken' in get('.wiki-body').text
    assert browser.execute_script('return savedSidebar===document.querySelector(".sidebar")')
    assert subprocess.run(['git', '--git-dir=' + bare, 'cat-file', '-e', 'refs/heads/draftnote:notes/' + note_id + '.json'], capture_output=True).returncode != 0
    browser.refresh()
    wait.until(lambda _: get('[data-transfer-kind=copy]').is_enabled())
    readonly()
    published = (docs / 'published/source.html').read_bytes()
    browser.execute_script('window.wikiWorkspaceNavigation.open(arguments[0])', '/draftnote/note?id=plain')
    wait.until(lambda _: browser.find_elements(By.CSS_SELECTOR, '[data-note-delete]') and get('[data-note-delete]').is_enabled())
    browser.set_window_size(390, 844)
    assert browser.execute_script('return document.documentElement.scrollWidth <= innerWidth')
    before = git('rev-parse', 'refs/heads/draftnote')
    get('[data-note-delete]').click()
    alert = wait.until(conditions.alert_is_present())
    assert '删除' in alert.text and 'Git' in alert.text
    alert.dismiss()
    assert git('rev-parse', 'refs/heads/draftnote') == before
    git('cat-file', '-e', 'refs/heads/draftnote:notes/plain.json')
    get('[data-note-delete]').click()
    wait.until(conditions.alert_is_present()).accept()
    wait.until(lambda _: urlparse(browser.current_url).path == '/draftnote')
    wait.until(lambda _: not browser.find_elements(By.CSS_SELECTOR, '[data-nav-tree=draftnote] a[data-document=plain]'))
    assert subprocess.run(['git', '--git-dir=' + bare, 'cat-file', '-e', 'refs/heads/draftnote:notes/plain.json'], capture_output=True).returncode != 0
    assert (docs / 'published/source.html').read_bytes() == published
    print(json.dumps({'note_id': note_id, 'result': 'PASS: no duplicate formal title; formal delete cancel/confirm leaves Draftnote untouched; save exits editor; nested publication, overwrite/source cleanup, diagrams/tables, note deletion, mobile and stable sidebar'}, ensure_ascii=False))
except Exception:
    print('URL:', browser.current_url)
    print('STATUS:', browser.execute_script('return document.querySelector("#transfer-status")?.textContent'))
    print('DIALOG:', browser.execute_script('return document.querySelector("#document-transfer-dialog")?.outerHTML'))
    print('BROWSER:', browser.get_log('browser'))
    raise
finally:
    browser.quit()
