import React, { useState, useContext, createContext, useRef } from "react";
import { ComponentPanel } from "./Editor";
import { TreeNode, Tree } from "./tree";
import { editableProps, editablePropsRender } from "./Components";
import { PageSettings } from "./PageSettings";
import { treeToHtml } from "./htmlRenderer";

import {
  WaTab,
  WaTabGroup,
  WaDivider,
  WaButton,
  WaCallout,
  WaIcon,
  WaCopyButton,
  WaTabPanel,
} from "@awesome.me/webawesome/dist/react";

import {
  DndContext,
  DragEndEvent,
  DragStartEvent,
  DragOverlay,
  PointerSensor,
  useSensor,
  useSensors,
} from "@dnd-kit/core";
import { arrayMove } from "@dnd-kit/sortable";
import { v4 as uuid } from "uuid";
import CodeMirrorComponent from "./CodeMirrorComponent";

interface ActiveItem {
  id: string;
  type: string;
}

interface PageMetaData {
  js: string;
  css: string;
  title: string;
  description: string;
  active: boolean;
  protected: boolean;
  pageUrl: string;
  baseUrl: string;
  webhookPaths: string[];
}

// component library components ids are missing
// Try nested structure
type CanvasItemsContextType = {
  canvasItems: Tree;
  setCanvasItems: React.Dispatch<React.SetStateAction<Tree>>;
  activeItem: ActiveItem | null;
  setActiveItem: React.Dispatch<React.SetStateAction<ActiveItem> | null>;
  containerRef: React.MutableRefObject<HTMLElement | null>;

  pageMetaData: {};
  setPageMetadata: React.Dispatch<React.SetStateAction<PageMetaData>>;
  previewTab: Window | null;
  setPreviewTab: React.Dispatch<React.SetStateAction<Window | null>>;
};

const CanvasItemsContext = createContext<CanvasItemsContextType>({
  canvasItems: new Tree(),
  setCanvasItems: () => {},
  activeItem: null,
  setActiveItem: () => {},
  containerRef: null,
  pageMetaData: {},
  setPageMetadata: () => {},
  previewTab: null,
  setPreviewTab: () => {},
});

export const useCanvasItems = () => useContext(CanvasItemsContext);

const setupTree = () => {
  const tree = new Tree();
  const rootNode = new TreeNode(
    "dropzone",
    "CanvasDropZone",
    false,
    editableProps["CanvasDropZone"]
  );
  tree.root = rootNode;
  return tree;
};
// Provider component to wrap your app
export const CanvasItemsProvider: React.FC<{ children: React.ReactNode }> = ({
  children,
}) => {
  const containerRef = useRef(null);
  const loadedTree = window.pageData.canvasState;
  let tree = null;
  if (loadedTree && Object.keys(loadedTree).length !== 0) {
    tree = new Tree();
    tree.root = window.pageData.canvasState;
  } else {
    tree = setupTree();
  }

  const [canvasItems, setCanvasItems] = useState<Tree>(tree);
  const [activeItem, setActiveItem] = useState<ActiveItem>(null);
  const [activeDragLabel, setActiveDragLabel] = useState<string | null>(null);
  const [pageMetaData, setPageMetadata] = useState<PageMetaData>({
    title: window.pageData.title || "title",
    description: window.pageData.description || "description",
    active: window.pageData.active ?? true,
    protected: window.pageData.protected ?? false,
    pageUrl: window.pageData.path,
    baseUrl: window.pageData.baseUrl,
    js: window.pageData.js || "",
    css: window.pageData.css || "",
    webhookPaths: window.pageData.webhookPaths || [],
  });
  const [previewTab, setPreviewTab] = useState(null);

  function handleDragStart(event: DragStartEvent) {
    const componentName = event.active?.data?.current?.componentName || "";
    setActiveDragLabel(componentName.replace(/Component|Container/g, "").trim() || componentName);
  }

  function handleDragEnd(event: DragEndEvent) {
    setActiveDragLabel(null);
    const { active, over } = event;
    const dropZone = over?.data?.current.dropZone || false;
    const overData = over?.data?.current || {};
    const activeData = active?.data?.current || {};

    if (
      activeData.onCanvas === true &&
      dropZone === true &&
      activeData.currentParent !== over.id
    ) {
      // somehow drop event ends up like this
      const activeNode = canvasItems.search(active.id.toString());
      const collidingChild = activeNode.children.find(
        (child) => child.id === over.id
      );
      if (collidingChild) {
        return;
      }

      canvasItems.moveNode(active.id, over.id);
      setCanvasItems((prevTree) => {
        const newTree = new Tree();
        newTree.root = prevTree.root;
        return newTree;
      });
      //  dropping item to canvas
    } else if (dropZone === true && activeData.currentParent !== over.id) {
      const id = `${uuid()}-${activeData.componentName}`;
      let obj = { ...editableProps[activeData.componentName] };
      let tmp = new TreeNode(id, activeData.componentName, false, obj || {});

      for (let i = 1; i <= activeData.dropzoneCount; i++) {
        const childNode = new TreeNode(
          `${activeData.dropzoneComponentName}-${uuid()}`,
          activeData.dropzoneComponentName,
          false
        );
        tmp.children.push(childNode);
      }

      const targetId = over.id;
      const targetNode = canvasItems.search(targetId.toString());
      targetNode.children.push(tmp);
      setCanvasItems((prevTree) => {
        const newTree = new Tree();
        newTree.root = prevTree.root;
        return newTree;
      });
    } else if (
      dropZone === false &&
      overData &&
      overData.dropZone === undefined &&
      activeData.currentParent === overData.currentParent
    ) {
      const currentNode = canvasItems.search(activeData.currentParent);
      const activeIndex = activeData.sortable.index;
      const overIndex = overData.sortable.index;
      currentNode.children = arrayMove(currentNode.children, activeIndex, overIndex);
      setCanvasItems((prevTree) => {
        const newTree = new Tree();
        newTree.root = prevTree.root;
        return newTree;
      });
    }
  }

  const pointerSensor = useSensor(PointerSensor, {
    // Require the mouse to move by 10 pixels before activating
    activationConstraint: {
      distance: 10,
    },
  });

  const sensors = useSensors(pointerSensor);

  return (
    <CanvasItemsContext.Provider
      value={{
        canvasItems,
        setCanvasItems,
        activeItem,
        setActiveItem,
        containerRef,
        previewTab,
        setPreviewTab,
        pageMetaData,
        setPageMetadata,
      }}
    >
      <DndContext
        sensors={sensors}
        onDragStart={handleDragStart}
        onDragEnd={handleDragEnd}
      >
        {children}
        <DragOverlay dropAnimation={null}>
          {activeDragLabel ? (
            <div
              style={{
                background: "var(--primary-bg-color)",
                border: "2px solid var(--highlight-border-color)",
                borderRadius: "6px",
                padding: "6px 14px",
                fontSize: "13px",
                fontWeight: 500,
                boxShadow: "0 4px 16px rgba(0,0,0,0.18)",
                color: "var(--text-color)",
                cursor: "grabbing",
                userSelect: "none",
              }}
            >
              {activeDragLabel}
            </div>
          ) : null}
        </DragOverlay>
      </DndContext>
    </CanvasItemsContext.Provider>
  );
};

const Canvas = () => {
  const { canvasItems, pageMetaData, setPageMetadata } =
    useCanvasItems();

  return (
    <div id="builder-container">
      <WaTabGroup>
        <WaTab slot="nav" panel="canvas">
          Canvas
        </WaTab>
        <WaTab slot="nav" panel="pageGlobals">
          Settings
        </WaTab>
        <WaTab slot="nav" panel="css">
          CSS
        </WaTab>
        <WaTab slot="nav" panel="js">
          Javascript
        </WaTab>

        <WaTabPanel name="canvas">
          {canvasItems.renderTreeStructure(canvasItems.root)}
        </WaTabPanel>

        <WaTabPanel name="css">
          <div style={{ height: "100%", width: "100%", overflow: "hidden" }}>
            <CodeMirrorComponent
              key="css-editor"
              language="css"
              value={pageMetaData.css}
              setCode={(value) =>
                setPageMetadata({ ...pageMetaData, css: value })
              }
            />
          </div>
        </WaTabPanel>

        <WaTabPanel name="pageGlobals">
          <PageSettings />
        </WaTabPanel>

        <WaTabPanel name="js">
          <div style={{ height: "100%", width: "100%", overflow: "hidden" }}>
            <CodeMirrorComponent
              key="js-editor"
              language="js"
              value={pageMetaData.js}
              defaultText="/* Write javascript code  */"
              setCode={(value) =>
                setPageMetadata({ ...pageMetaData, js: value })
              }
            />
          </div>
        </WaTabPanel>
      </WaTabGroup>
    </div>
  );
};

const App = () => {
  return (
    <CanvasItemsProvider>
      <Header />
      <ComponentPanel />
      <Canvas />
      <PropEditor />
    </CanvasItemsProvider>
  );
};

function safeForScriptTag(js: string) {
  return js.replace(/<\/script>/gi, "<\\/script>");
}

function safeForStyleTag(css: string) {
  return css.replace(/<\/style>/gi, "<\\/style>");
}

function wrapWithHTML(htmlContent, pageMetadata) {
  let scriptTag = "";
  if (pageMetadata.js) {
    scriptTag = `<script id="rfJsEditor">${safeForScriptTag(pageMetadata.js)}</script>`;
  }

  let styleTag = "";
  if (pageMetadata.css) {
    styleTag = `<style id="rfCssEditor">${safeForStyleTag(pageMetadata.css)}</style>`;
  }

  const fullHTML = `
    <!DOCTYPE html>
    <html lang="en">
    <head>
      <meta charset="UTF-8">
      <meta name="viewport" content="width=device-width, initial-scale=1.0">
      <meta name="description" content="${pageMetadata.description}" >
      <link rel="stylesheet" href="/static/css/bulma.1.0.0.min.css"/>
      <style>
        body { margin: 0; }

        .app {
          width: 100%;
          max-width: 720px;
          margin: 48px auto;
          padding: 0 24px 64px;
          display: flex;
          flex-direction: column;
          gap: 1rem;
        }

        .rf-stack {
          display: flex;
          flex-direction: column;
          gap: 0.75rem;
        }
      </style>
      <title>${pageMetadata.title}</title>

      ${styleTag}
    </head>
    <body>
      <div class="app">
        ${htmlContent}
      </div>
      ${scriptTag}
    </body>
    </html>
  `;

  return fullHTML;
}

const Header = () => {
  const {
    canvasItems,
    containerRef,
    setCanvasItems,
    pageMetaData,
    previewTab,
    setPreviewTab,
    setActiveItem,
  } = useCanvasItems();

  // Web Awesome has no closable/auto-dismiss callout, so the "saved" notice is
  // rendered from state and cleared by a timer.
  const [savedNotice, setSavedNotice] = useState(false);
  const showSavedNotice = () => {
    setSavedNotice(true);
    window.setTimeout(() => setSavedNotice(false), 3000);
  };
  const url = `${window.pageData.baseUrl}/page/${pageMetaData.pageUrl}`;
  const backUrl = `${window.pageData.baseUrl}/blocks/${window.pageData.blockId}`;
  return (
    <div className="header">
      {savedNotice && (
        <WaCallout variant="success">
          <WaIcon slot="icon" name="check2-circle" />
          <strong>Your changes have been saved</strong>
        </WaCallout>
      )}
      <div className="is-flex is-align-items-center mr-8">
        <WaButton href={backUrl} className="mr-2">
          <WaIcon name="arrow-left" label="Back" />
        </WaButton>
        <p id="pageUrl">{url}</p>
        <WaCopyButton from="pageUrl" />
      </div>
      <div className="is-flex is-align-items-center" style={{ gap: "5px" }}>
        <WaButton
          size="s"
          onClick={() => {
            const result = window.confirm(
              "Are you sure you want to clear canvas?"
            );
            if (result) {
              setupTree();
              setCanvasItems((_) => {
                setActiveItem(null);
                return setupTree();
              });
            }
          }}
        >
          <WaIcon slot="start" name="eraser" />
          Clear
        </WaButton>
        <WaButton
          size="s"
          onClick={async () => {
            const htmlContent = await treeToHtml(canvasItems.root);

            let newWindow = null;

            if (previewTab == null || previewTab.closed) {
              newWindow = window.open("", "_blank");
              setPreviewTab(newWindow);
            } else {
              newWindow = previewTab;
            }

            newWindow.document.write(wrapWithHTML(htmlContent, pageMetaData));
            newWindow.document.close();
          }}
        >
          <WaIcon slot="start" name="easel3"></WaIcon>
          Preview
        </WaButton>
        {import.meta.env.MODE == "development" && (
          <WaButton
            size="s"
            onClick={() => {
              console.log("canvasItems", canvasItems);
            }}
          >
            {" "}
            Debug{" "}
          </WaButton>
        )}
        <WaButton
          size="s"
          onClick={async () => {
            const htmlContent = await treeToHtml(canvasItems.root);
            const htmlOutput = wrapWithHTML(htmlContent, pageMetaData);
            const { title, description, active, protected: isProtected, ...otherMetaData } =
              pageMetaData;
            const pageData = {
              title: title,
              path: url,
              description: description,
              active: active,
              protected: isProtected,
              metadata: otherMetaData,
              canvasItems: canvasItems,
              htmlOutput: htmlOutput,
            };

            try {
              const response = await fetch(
                `${window.pageData.baseUrl}/pages/${window.pageData.pageId}`,
                {
                  method: "PATCH",
                  headers: {
                    "Content-Type": "application/json",
                  },
                  body: JSON.stringify(pageData),
                }
              );

              if (response.ok) {
                showSavedNotice();
              }
            } catch (error) {
              console.error("Error:", error);
            }
          }}
        >
          <WaIcon slot="start" name="floppy"></WaIcon>
          Save
        </WaButton>
      </div>
    </div>
  );
};

function PropEditor() {
  const [isVisible, setIsVisible] = useState(false);
  const { activeItem, canvasItems, setCanvasItems } = useCanvasItems();

  const toggleVisibility = () => {
    setIsVisible(!isVisible);
  };

  function propsRender() {
    function handlePropOnChange(propKey: string, newValue: string | Object) {
      const canvasItem = canvasItems.search(activeItem?.id);
      if (canvasItem === null) return;

      if (canvasItem.editableProps == undefined) {
        canvasItem.editableProps = { [propKey]: newValue };
      } else {
        if (
          propKey == "style" &&
          canvasItem.editableProps[propKey] !== null &&
          typeof newValue === "object"
        ) {
          canvasItem.editableProps[propKey] = {
            ...canvasItem.editableProps[propKey],
            ...newValue,
          };
        } else {
          canvasItem.editableProps[propKey] = newValue;
        }
      }

      setCanvasItems((prevTree) => {
        const newTree = new Tree();
        newTree.root = prevTree.root;
        return newTree;
      });
    }

    if (activeItem == null) {
      return (
        <div className="props-empty-state">
          <WaIcon name="cursor" />
          <p>Select a component<br />to edit its props</p>
        </div>
      );
    }

    const propEntries = editablePropsRender[activeItem?.type];
    const canvasItem = canvasItems.search(activeItem?.id);

    if (propEntries === undefined) {
      return <></>;
    }

    return Object.entries(propEntries).map(([key, renderFunc], index) => {
      if (key === "style" && Array.isArray(renderFunc)) {
        const currentValues = canvasItem.editableProps[key];
        return Object.entries(currentValues).map(([key, value], idx) => {
          let obj = { [key]: value };
          return (
            <div className="prop-section" key={`style-${key}-${idx}`}>
              {renderFunc[idx](handlePropOnChange, obj)}
            </div>
          );
        });
      } else {
        const currentValue = canvasItem.editableProps[key];
        return (
          <div className="prop-section" key={`prop-${key}`}>
            {renderFunc(handlePropOnChange, currentValue)}
          </div>
        );
      }
    });
  }

  const componentLabel = activeItem?.type
    ? activeItem.type.replace(/Component$/, '').replace(/([A-Z])/g, ' $1').trim()
    : null;

  return (
    <aside className={`rightAside ${isVisible ? "show" : ""}`}>
      <button className="menuRightbtn" onClick={toggleVisibility}>
        <WaIcon name="arrow-left"></WaIcon>
      </button>
      <div className="props-panel-header">
        <p className="props-panel-title">Props</p>
        {componentLabel && (
          <span className="props-panel-component-type">{componentLabel}</span>
        )}
      </div>
      <div className="flex-grid">
        {propsRender()}
      </div>
    </aside>
  );
}

export default App;
